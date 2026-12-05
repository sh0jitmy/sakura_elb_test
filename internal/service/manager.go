// Copyright 2026 sh0jitmy
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// Author: sh0jitmy

package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
)

// ProxyLBSummary is a concise representation of a ProxyLB resource for list and cleanup views.
type ProxyLBSummary struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Description      string    `json:"description,omitempty"`
	Tags             []string  `json:"tags,omitempty"`
	Plan             int       `json:"plan"`
	Region           string    `json:"region"`
	FQDN             string    `json:"fqdn,omitempty"`
	VirtualIPAddress string    `json:"virtual_ip_address,omitempty"`
	Availability     string    `json:"availability"`
	CreatedAt        time.Time `json:"created_at"`
}

// ProxyLBInspection aggregates configuration, health, certificate metadata, and monitoring datapoints.
type ProxyLBInspection struct {
	Summary             ProxyLBSummary       `json:"summary"`
	BindPortCount       int                  `json:"bind_port_count"`
	ServerCount         int                  `json:"server_count"`
	RuleCount           int                  `json:"rule_count"`
	Health              *HealthSummary       `json:"health,omitempty"`
	Certificate         *CertificateMetadata `json:"certificate,omitempty"`
	MonitorDatapoints   int                  `json:"monitor_datapoints"`
	LatestActiveConns   float64              `json:"latest_active_connections,omitempty"`
	LatestConnsPerSec   float64              `json:"latest_connections_per_sec,omitempty"`
	CertificateNotFound bool                 `json:"certificate_not_found,omitempty"`
}

// HealthSummary summarizes live ProxyLB health status.
type HealthSummary struct {
	CurrentVIP  string  `json:"current_vip"`
	ActiveConn  int     `json:"active_conn"`
	CPS         float64 `json:"cps"`
	ServerCount int     `json:"server_count"`
}

// CertificateMetadata stores non-sensitive certificate metadata (never raw private keys).
type CertificateMetadata struct {
	CommonName string    `json:"common_name"`
	AltNames   string    `json:"alt_names,omitempty"`
	EndDate    time.Time `json:"end_date"`
}

// CleanupResult reports which ELB resources matched and were deleted (or would be deleted in dry-run).
type CleanupResult struct {
	DryRun  bool             `json:"dry_run"`
	Matched []ProxyLBSummary `json:"matched"`
	Deleted []string         `json:"deleted,omitempty"`
	Errors  []string         `json:"errors,omitempty"`
}

// Manager provides operational list, inspect, and orphan-cleanup workflows for ProxyLB resources.
type Manager struct {
	api    iaas.ProxyLBAPI
	logger *slog.Logger
}

// NewManager creates a Manager backed by an iaas.ProxyLBAPI implementation.
func NewManager(api iaas.ProxyLBAPI, logger *slog.Logger) (*Manager, error) {
	if api == nil {
		return nil, errors.New("proxylb API client must not be nil")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{api: api, logger: logger}, nil
}

// List returns ProxyLB resources optionally filtered by tag and/or name prefix.
func (m *Manager) List(ctx context.Context, tag, namePrefix string) ([]ProxyLBSummary, error) {
	found, err := m.api.Find(ctx, &iaas.FindCondition{})
	if err != nil {
		return nil, fmt.Errorf("failed to find ProxyLB resources: %w", err)
	}

	summaries := make([]ProxyLBSummary, 0, len(found.ProxyLBs))
	for _, lb := range found.ProxyLBs {
		if !matchesFilter(lb, tag, namePrefix) {
			continue
		}
		summaries = append(summaries, toSummary(lb))
	}
	return summaries, nil
}

// Inspect reads configuration, health status, certificate metadata, and recent connection metrics for one ELB.
func (m *Manager) Inspect(ctx context.Context, id types.ID) (*ProxyLBInspection, error) {
	if id.IsEmpty() {
		return nil, errors.New("proxylb ID must not be empty")
	}

	lb, err := m.api.Read(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to read ProxyLB %s: %w", id, err)
	}

	inspection := &ProxyLBInspection{
		Summary:       toSummary(lb),
		BindPortCount: len(lb.BindPorts),
		ServerCount:   len(lb.Servers),
		RuleCount:     len(lb.Rules),
	}

	health, healthErr := m.api.HealthStatus(ctx, id)
	if healthErr == nil && health != nil {
		inspection.Health = &HealthSummary{
			CurrentVIP:  health.CurrentVIP,
			ActiveConn:  health.ActiveConn,
			CPS:         health.CPS,
			ServerCount: len(health.Servers),
		}
	} else if healthErr != nil {
		m.logger.Warn("Failed to fetch ProxyLB health status", "id", id.String(), "error", healthErr)
	}

	certs, certErr := m.api.GetCertificates(ctx, id)
	if certErr == nil && certs != nil && certs.PrimaryCert != nil {
		inspection.Certificate = &CertificateMetadata{
			CommonName: certs.PrimaryCert.CertificateCommonName,
			AltNames:   certs.PrimaryCert.CertificateAltNames,
			EndDate:    certs.PrimaryCert.CertificateEndDate,
		}
	} else if certErr != nil {
		if iaas.IsNotFoundError(certErr) {
			inspection.CertificateNotFound = true
		} else {
			m.logger.Warn("Failed to fetch ProxyLB certificates", "id", id.String(), "error", certErr)
		}
	}

	end := time.Now().UTC().Truncate(time.Second)
	activity, monErr := m.api.MonitorConnection(ctx, id, &iaas.MonitorCondition{
		Start: end.Add(-1 * time.Hour),
		End:   end,
	})
	if monErr == nil && activity != nil {
		inspection.MonitorDatapoints = len(activity.Values)
		if len(activity.Values) > 0 {
			latest := activity.Values[len(activity.Values)-1]
			inspection.LatestActiveConns = latest.ActiveConnections
			inspection.LatestConnsPerSec = latest.ConnectionsPerSec
		}
	} else if monErr != nil {
		m.logger.Warn("Failed to fetch ProxyLB monitor connection metrics", "id", id.String(), "error", monErr)
	}

	return inspection, nil
}

// Cleanup deletes leftover test ProxyLB resources matching tag and/or namePrefix.
// To prevent accidental mass deletion, at least one of tag or namePrefix must be specified.
func (m *Manager) Cleanup(ctx context.Context, tag, namePrefix string, dryRun bool) (*CleanupResult, error) {
	if strings.TrimSpace(tag) == "" && strings.TrimSpace(namePrefix) == "" {
		return nil, errors.New("at least one of tag or namePrefix must be specified for safe cleanup")
	}

	matched, err := m.List(ctx, tag, namePrefix)
	if err != nil {
		return nil, err
	}

	result := &CleanupResult{
		DryRun:  dryRun,
		Matched: matched,
	}
	if dryRun {
		return result, nil
	}

	for _, item := range matched {
		id := types.StringID(item.ID)
		if delErr := m.api.Delete(ctx, id); delErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("%s (%s): %v", item.ID, item.Name, delErr))
			continue
		}
		result.Deleted = append(result.Deleted, item.ID)
		m.logger.Info("Deleted matched test ELB", "id", item.ID, "name", item.Name)
	}

	return result, nil
}

func matchesFilter(lb *iaas.ProxyLB, tag, namePrefix string) bool {
	if tag != "" && !slices.Contains(lb.Tags, tag) {
		return false
	}
	if namePrefix != "" && !strings.HasPrefix(lb.Name, namePrefix) {
		return false
	}
	return true
}

func toSummary(lb *iaas.ProxyLB) ProxyLBSummary {
	tags := make([]string, len(lb.Tags))
	copy(tags, lb.Tags)
	return ProxyLBSummary{
		ID:               lb.ID.String(),
		Name:             lb.Name,
		Description:      lb.Description,
		Tags:             tags,
		Plan:             lb.Plan.Int(),
		Region:           lb.Region.String(),
		FQDN:             lb.FQDN,
		VirtualIPAddress: lb.VirtualIPAddress,
		Availability:     string(lb.Availability),
		CreatedAt:        lb.CreatedAt,
	}
}

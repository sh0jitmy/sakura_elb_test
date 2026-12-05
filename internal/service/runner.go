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
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/search/keys"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sh0jitmy/sakura_elb_test/internal/certutil"
	"github.com/sh0jitmy/sakura_elb_test/internal/domain"
)

// Runner orchestrates Enhanced Load Balancer (ProxyLB) API tests via sacloud-sdk-go.
type Runner struct {
	api    iaas.ProxyLBAPI
	cfg    domain.TestConfig
	logger *slog.Logger
	nowFn  func() time.Time
}

// NewRunner constructs a Runner after validating configuration.
func NewRunner(api iaas.ProxyLBAPI, cfg domain.TestConfig, logger *slog.Logger) (*Runner, error) {
	if api == nil {
		return nil, errors.New("proxylb API client must not be nil")
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid test config: %w", err)
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Runner{
		api:    api,
		cfg:    cfg,
		logger: logger,
		nowFn:  time.Now,
	}, nil
}

// Run executes the requested suite (all, crud, settings, cert, or monitor) and returns a report.
func (r *Runner) Run(ctx context.Context, suite domain.SuiteName) (*domain.SuiteReport, error) {
	if suite == "" {
		suite = domain.SuiteAll
	}
	if _, err := domain.ParseSuiteName(string(suite)); err != nil {
		return nil, err
	}

	runCtx, cancel := context.WithTimeout(ctx, r.cfg.Timeout)
	defer cancel()

	report := domain.NewSuiteReport(suite, r.cfg.Region, r.nowFn())
	r.logger.Info("Starting Sakura Cloud ELB API test suite",
		"suite", string(suite),
		"region", r.cfg.Region,
		"plan", r.cfg.Plan,
	)

	suites := []domain.SuiteName{suite}
	if suite == domain.SuiteAll {
		suites = []domain.SuiteName{
			domain.SuiteCRUD,
			domain.SuiteSettings,
			domain.SuiteCert,
			domain.SuiteMonitor,
		}
	}

	for _, s := range suites {
		switch s {
		case domain.SuiteCRUD:
			r.runCRUDSuite(runCtx, report)
		case domain.SuiteSettings:
			r.runSettingsSuite(runCtx, report)
		case domain.SuiteCert:
			r.runCertSuite(runCtx, report)
		case domain.SuiteMonitor:
			r.runMonitorSuite(runCtx, report)
		}
	}

	report.Finalize(r.nowFn())
	r.logger.Info("Completed Sakura Cloud ELB API test suite",
		"suite", string(suite),
		"passed", report.Passed,
		"failed", report.Failed,
		"skipped", report.Skipped,
		"duration_ms", report.DurationMs,
	)
	return report, nil
}

func (r *Runner) runStep(
	report *domain.SuiteReport,
	suite domain.SuiteName,
	name string,
	fn func() (string, error),
) bool {
	start := r.nowFn()
	detail, err := fn()
	elapsed := r.nowFn().Sub(start).Milliseconds()

	if err != nil {
		r.logger.Error("API test step failed",
			"suite", string(suite),
			"step", name,
			"duration_ms", elapsed,
			"error", err,
		)
		report.AddStep(domain.StepResult{
			Suite:      suite,
			Name:       name,
			Status:     domain.StatusFailed,
			DurationMs: elapsed,
			Detail:     detail,
			Error:      err.Error(),
		})
		return false
	}

	r.logger.Info("API test step passed",
		"suite", string(suite),
		"step", name,
		"duration_ms", elapsed,
		"detail", detail,
	)
	report.AddStep(domain.StepResult{
		Suite:      suite,
		Name:       name,
		Status:     domain.StatusPassed,
		DurationMs: elapsed,
		Detail:     detail,
	})
	return true
}

func (r *Runner) skipStep(report *domain.SuiteReport, suite domain.SuiteName, name, reason string) {
	r.logger.Info("API test step skipped", "suite", string(suite), "step", name, "reason", reason)
	report.AddStep(domain.StepResult{
		Suite:  suite,
		Name:   name,
		Status: domain.StatusSkipped,
		Detail: reason,
	})
}

func (r *Runner) resourceName(suffix string) string {
	ts := r.nowFn().UTC().Format("20060102-150405")
	return fmt.Sprintf("%s-%s-%s", r.cfg.NamePrefix, suffix, ts)
}

func (r *Runner) baseCreateRequest(name, description string) *iaas.ProxyLBCreateRequest {
	req := &iaas.ProxyLBCreateRequest{
		Name:        name,
		Description: description,
		Tags:        types.Tags{r.cfg.Tag},
		Plan:        types.EProxyLBPlan(r.cfg.Plan),
		Region:      types.EProxyLBRegion(r.cfg.Region),
		HealthCheck: &iaas.ProxyLBHealthCheck{
			Protocol:  types.ProxyLBProtocols.HTTP,
			Path:      "/",
			DelayLoop: 10,
		},
		BindPorts: []*iaas.ProxyLBBindPort{
			{
				ProxyMode: types.ProxyLBProxyModes.HTTP,
				Port:      80,
			},
		},
		Timeout: &iaas.ProxyLBTimeout{
			InactiveSec: 10,
		},
		UseVIPFailover: r.cfg.UseVIPFailover,
	}
	if r.cfg.SorryServerIP != "" {
		req.SorryServer = &iaas.ProxyLBSorryServer{
			IPAddress: r.cfg.SorryServerIP,
			Port:      80,
		}
	}
	return req
}

func (r *Runner) cleanupResource(ctx context.Context, id types.ID, failed bool) {
	if id.IsEmpty() {
		return
	}
	if failed && r.cfg.KeepOnFailure {
		r.logger.Warn("Keeping ELB resource for debugging because keep_on_failure is enabled", "id", id.String())
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()

	if err := r.api.Delete(cleanupCtx, id); err != nil {
		if !iaas.IsNotFoundError(err) {
			r.logger.Error("Failed to cleanup test ELB resource", "id", id.String(), "error", err)
		}
		return
	}
	r.logger.Info("Cleaned up test ELB resource", "id", id.String())
}

// runCRUDSuite verifies Create, Read, Find, Update, ChangePlan, and Delete (+ NotFound) APIs.
func (r *Runner) runCRUDSuite(ctx context.Context, report *domain.SuiteReport) {
	suite := domain.SuiteCRUD
	name := r.resourceName("crud")
	var created *iaas.ProxyLB
	deleted := false

	defer func() {
		if created != nil && !deleted {
			r.cleanupResource(ctx, created.ID, report.HasFailures())
		}
	}()

	if !r.runStep(report, suite, "Create", func() (string, error) {
		res, err := r.api.Create(ctx, r.baseCreateRequest(name, "CRUD API test"))
		if err != nil {
			return "", err
		}
		if res == nil || res.ID.IsEmpty() {
			return "", errors.New("created ProxyLB has empty ID")
		}
		if res.Name != name {
			return "", fmt.Errorf("expected name %q, got %q", name, res.Name)
		}
		if res.Plan != types.EProxyLBPlan(r.cfg.Plan) {
			return "", fmt.Errorf("expected plan %d, got %d", r.cfg.Plan, res.Plan)
		}
		created = res
		report.AddCreatedResourceID(res.ID.String())
		return fmt.Sprintf("id=%s fqdn=%s vip=%s", res.ID, res.FQDN, res.VirtualIPAddress), nil
	}) {
		return
	}

	r.runStep(report, suite, "Read", func() (string, error) {
		res, err := r.api.Read(ctx, created.ID)
		if err != nil {
			return "", err
		}
		if res.ID != created.ID {
			return "", fmt.Errorf("expected id %s, got %s", created.ID, res.ID)
		}
		if res.Name != name {
			return "", fmt.Errorf("expected name %q, got %q", name, res.Name)
		}
		if !slices.Contains(res.Tags, r.cfg.Tag) {
			return "", fmt.Errorf("expected tag %q in %v", r.cfg.Tag, res.Tags)
		}
		return fmt.Sprintf("id=%s availability=%s", res.ID, res.Availability), nil
	})

	r.runStep(report, suite, "Find", func() (string, error) {
		cond := &iaas.FindCondition{
			Filter: search.Filter{
				search.Key(keys.Name): search.PartialMatch(name),
			},
		}
		found, err := r.api.Find(ctx, cond)
		if err != nil {
			return "", err
		}
		for _, item := range found.ProxyLBs {
			if item.ID == created.ID {
				return fmt.Sprintf("matched id=%s (total=%d)", created.ID, found.Total), nil
			}
		}
		return "", fmt.Errorf("created ProxyLB %s not found in Find result (count=%d)", created.ID, found.Count)
	})

	updatedName := name + "-upd"
	r.runStep(report, suite, "Update", func() (string, error) {
		req := &iaas.ProxyLBUpdateRequest{
			Name:        updatedName,
			Description: "CRUD API test updated",
			Tags:        types.Tags{r.cfg.Tag, "updated"},
			HealthCheck: &iaas.ProxyLBHealthCheck{
				Protocol:  types.ProxyLBProtocols.HTTP,
				Path:      "/healthz",
				DelayLoop: 20,
			},
			BindPorts: []*iaas.ProxyLBBindPort{
				{
					ProxyMode: types.ProxyLBProxyModes.HTTP,
					Port:      80,
				},
			},
			Timeout: &iaas.ProxyLBTimeout{
				InactiveSec: 20,
			},
		}
		res, err := r.api.Update(ctx, created.ID, req)
		if err != nil {
			return "", err
		}
		if res.Name != updatedName {
			return "", fmt.Errorf("expected updated name %q, got %q", updatedName, res.Name)
		}
		if res.Description != req.Description {
			return "", fmt.Errorf("expected description %q, got %q", req.Description, res.Description)
		}
		if res.HealthCheck == nil || res.HealthCheck.Path != "/healthz" || res.HealthCheck.DelayLoop != 20 {
			return "", fmt.Errorf("unexpected health check after update: %+v", res.HealthCheck)
		}
		return fmt.Sprintf("name=%s health_path=%s", res.Name, res.HealthCheck.Path), nil
	})

	if r.cfg.SkipPlanChange {
		r.skipStep(report, suite, "ChangePlan", "skipped by configuration (skip_plan_change=true)")
	} else {
		r.runStep(report, suite, "ChangePlan", func() (string, error) {
			region := types.EProxyLBRegion(r.cfg.Region)
			targetPlan := types.EProxyLBPlan(r.cfg.UpgradePlan)
			sc := types.ProxyLBServiceClass(targetPlan, region)

			res, err := r.api.ChangePlan(ctx, created.ID, &iaas.ProxyLBChangePlanRequest{
				ServiceClass: sc,
			})
			if err != nil {
				return "", err
			}
			if res.Plan != targetPlan {
				return "", fmt.Errorf("expected plan %d after ChangePlan, got %d", targetPlan, res.Plan)
			}

			// Restore original plan to verify downgrade path as well.
			origPlan := types.EProxyLBPlan(r.cfg.Plan)
			origSC := types.ProxyLBServiceClass(origPlan, region)
			restored, restoreErr := r.api.ChangePlan(ctx, created.ID, &iaas.ProxyLBChangePlanRequest{
				ServiceClass: origSC,
			})
			if restoreErr != nil {
				return "", fmt.Errorf("failed to restore plan to %d: %w", origPlan, restoreErr)
			}
			if restored.Plan != origPlan {
				return "", fmt.Errorf("expected restored plan %d, got %d", origPlan, restored.Plan)
			}
			return fmt.Sprintf("changed %d -> %d -> %d", origPlan, targetPlan, restored.Plan), nil
		})
	}

	if r.runStep(report, suite, "Delete", func() (string, error) {
		if err := r.api.Delete(ctx, created.ID); err != nil {
			return "", err
		}
		deleted = true
		return fmt.Sprintf("deleted id=%s", created.ID), nil
	}) {
		r.runStep(report, suite, "VerifyDeleted", func() (string, error) {
			_, err := r.api.Read(ctx, created.ID)
			if err == nil {
				return "", fmt.Errorf("expected NotFound error after deleting %s, got nil", created.ID)
			}
			if !iaas.IsNotFoundError(err) {
				return "", fmt.Errorf("expected NotFound error after deleting %s, got: %w", created.ID, err)
			}
			return "confirmed 404 NotFound", nil
		})
	}
}

// runSettingsSuite verifies UpdateSettings and all detailed ProxyLB configurations.
func (r *Runner) runSettingsSuite(ctx context.Context, report *domain.SuiteReport) {
	suite := domain.SuiteSettings
	name := r.resourceName("settings")
	var created *iaas.ProxyLB

	defer func() {
		if created != nil {
			r.cleanupResource(ctx, created.ID, report.HasFailures())
		}
	}()

	if !r.runStep(report, suite, "CreateBase", func() (string, error) {
		res, err := r.api.Create(ctx, r.baseCreateRequest(name, "Detailed settings API test"))
		if err != nil {
			return "", err
		}
		created = res
		report.AddCreatedResourceID(res.ID.String())
		return fmt.Sprintf("id=%s", res.ID), nil
	}) {
		return
	}

	r.runStep(report, suite, "UpdateDetailedSettings", func() (string, error) {
		req := r.buildDetailedSettingsRequest(created.SettingsHash)
		res, err := r.api.UpdateSettings(ctx, created.ID, req)
		if err != nil {
			return "", err
		}

		if err := verifyDetailedSettings(req, res); err != nil {
			return "", err
		}
		created = res
		return fmt.Sprintf("bind_ports=%d servers=%d rules=%d", len(res.BindPorts), len(res.Servers), len(res.Rules)), nil
	})

	r.runStep(report, suite, "ReadBackDetailedSettings", func() (string, error) {
		res, err := r.api.Read(ctx, created.ID)
		if err != nil {
			return "", err
		}
		expected := r.buildDetailedSettingsRequest(created.SettingsHash)
		if err := verifyDetailedSettings(expected, res); err != nil {
			return "", err
		}
		return fmt.Sprintf("verified persisted settings (hash=%s)", res.SettingsHash), nil
	})

	r.runStep(report, suite, "UpdateToMinimalSettings", func() (string, error) {
		minReq := &iaas.ProxyLBUpdateSettingsRequest{
			HealthCheck: &iaas.ProxyLBHealthCheck{
				Protocol:  types.ProxyLBProtocols.TCP,
				DelayLoop: 10,
			},
			BindPorts: []*iaas.ProxyLBBindPort{},
			Servers:   []*iaas.ProxyLBServer{},
			Rules:     []*iaas.ProxyLBRule{},
			LetsEncrypt: &iaas.ProxyLBACMESetting{
				Enabled: false,
			},
			StickySession: &iaas.ProxyLBStickySession{
				Enabled: false,
			},
			Gzip: &iaas.ProxyLBGzip{
				Enabled: false,
			},
			BackendHttpKeepAlive: &iaas.ProxyLBBackendHttpKeepAlive{
				Mode: types.ProxyLBBackendHttpKeepAlive.Safe,
			},
			ProxyProtocol: &iaas.ProxyLBProxyProtocol{
				Enabled: false,
			},
			Syslog: &iaas.ProxyLBSyslog{
				Server: "",
				Port:   514,
			},
			Timeout: &iaas.ProxyLBTimeout{
				InactiveSec: 10,
			},
			StrictRule: &iaas.ProxyLBStrictRule{
				Enabled: false,
			},
			SettingsHash: created.SettingsHash,
		}
		res, err := r.api.UpdateSettings(ctx, created.ID, minReq)
		if err != nil {
			return "", err
		}
		if res.HealthCheck == nil || res.HealthCheck.Protocol != types.ProxyLBProtocols.TCP {
			return "", fmt.Errorf("expected TCP health check after reset, got %+v", res.HealthCheck)
		}
		if len(res.BindPorts) != 0 || len(res.Servers) != 0 || len(res.Rules) != 0 {
			return "", fmt.Errorf("expected empty bind_ports/servers/rules, got %d/%d/%d",
				len(res.BindPorts), len(res.Servers), len(res.Rules))
		}
		if res.Gzip != nil && res.Gzip.Enabled {
			return "", errors.New("expected gzip disabled after reset")
		}
		return "reset to minimal TCP configuration", nil
	})
}

func (r *Runner) buildDetailedSettingsRequest(settingsHash string) *iaas.ProxyLBUpdateSettingsRequest {
	bindPorts := []*iaas.ProxyLBBindPort{
		{
			ProxyMode:       types.ProxyLBProxyModes.HTTP,
			Port:            80,
			RedirectToHTTPS: true,
			AddResponseHeader: []*iaas.ProxyLBResponseHeader{
				{
					Header: "Cache-Control",
					Value:  "public, max-age=60",
				},
			},
		},
		{
			ProxyMode:    types.ProxyLBProxyModes.HTTPS,
			Port:         443,
			SupportHTTP2: true,
			SSLPolicy:    "TLS-1-3-2021-06",
		},
	}

	var servers []*iaas.ProxyLBServer
	if r.cfg.Server1IP != "" {
		servers = append(servers, &iaas.ProxyLBServer{
			IPAddress:   r.cfg.Server1IP,
			Port:        80,
			ServerGroup: "group1",
			Enabled:     true,
		})
	}
	if r.cfg.Server2IP != "" {
		servers = append(servers, &iaas.ProxyLBServer{
			IPAddress:   r.cfg.Server2IP,
			Port:        8080,
			ServerGroup: "group2",
			Enabled:     true,
		})
	}

	rules := []*iaas.ProxyLBRule{
		{
			Host:             "www.example.com",
			Path:             "/fixed-response",
			Action:           types.ProxyLBRuleActions.Fixed,
			FixedStatusCode:  types.ProxyLBFixedStatusCodes.OK,
			FixedContentType: types.ProxyLBFixedContentTypes.Plain,
			FixedMessageBody: "ok",
		},
		{
			Host:               "www.example.com",
			Path:               "/redirect",
			Action:             types.ProxyLBRuleActions.Redirect,
			RedirectLocation:   "https://redirect.example.com",
			RedirectStatusCode: types.ProxyLBRedirectStatusCodes.Found,
		},
	}
	if r.cfg.Server1IP != "" {
		rules = append([]*iaas.ProxyLBRule{
			{
				Host:        "www.example.com",
				Path:        "/api",
				SourceIPs:   "192.168.0.1,192.168.1.0/24",
				ServerGroup: "group1",
				Action:      types.ProxyLBRuleActions.Forward,
			},
			{
				RequestHeaderName:            "X-Test-Client",
				RequestHeaderValue:           "sakura-*",
				RequestHeaderValueIgnoreCase: true,
				RequestHeaderValueNotMatch:   false,
				ServerGroup:                  "group1",
				Action:                       types.ProxyLBRuleActions.Forward,
			},
		}, rules...)
	}

	req := &iaas.ProxyLBUpdateSettingsRequest{
		HealthCheck: &iaas.ProxyLBHealthCheck{
			Protocol:  types.ProxyLBProtocols.HTTP,
			Path:      "/health",
			DelayLoop: 15,
		},
		BindPorts: bindPorts,
		Servers:   servers,
		Rules:     rules,
		LetsEncrypt: &iaas.ProxyLBACMESetting{
			Enabled: false,
		},
		StickySession: &iaas.ProxyLBStickySession{
			Enabled: true,
			Method:  "cookie",
		},
		Gzip: &iaas.ProxyLBGzip{
			Enabled: true,
		},
		BackendHttpKeepAlive: &iaas.ProxyLBBackendHttpKeepAlive{
			Mode: types.ProxyLBBackendHttpKeepAlive.Aggressive,
		},
		ProxyProtocol: &iaas.ProxyLBProxyProtocol{
			Enabled: true,
		},
		Syslog: &iaas.ProxyLBSyslog{
			Server: r.cfg.SyslogServerIP,
			Port:   r.cfg.SyslogPort,
		},
		Timeout: &iaas.ProxyLBTimeout{
			InactiveSec: 30,
		},
		OriginGuard: &iaas.ProxyLBOriginGuard{
			Token: fmt.Sprintf("%s-origin-guard", r.cfg.NamePrefix),
		},
		StrictRule: &iaas.ProxyLBStrictRule{
			Enabled: true,
		},
		SettingsHash: settingsHash,
	}

	if r.cfg.SorryServerIP != "" {
		req.SorryServer = &iaas.ProxyLBSorryServer{
			IPAddress: r.cfg.SorryServerIP,
			Port:      80,
		}
	}

	return req
}

func verifyDetailedSettings(req *iaas.ProxyLBUpdateSettingsRequest, got *iaas.ProxyLB) error {
	if got == nil {
		return errors.New("nil ProxyLB response")
	}
	if len(got.BindPorts) != len(req.BindPorts) {
		return fmt.Errorf("expected %d bind ports, got %d", len(req.BindPorts), len(got.BindPorts))
	}
	if len(got.Servers) != len(req.Servers) {
		return fmt.Errorf("expected %d servers, got %d", len(req.Servers), len(got.Servers))
	}
	if len(got.Rules) != len(req.Rules) {
		return fmt.Errorf("expected %d rules, got %d", len(req.Rules), len(got.Rules))
	}
	if got.HealthCheck == nil || got.HealthCheck.Path != req.HealthCheck.Path || got.HealthCheck.DelayLoop != req.HealthCheck.DelayLoop {
		return fmt.Errorf("health check mismatch: expected %+v, got %+v", req.HealthCheck, got.HealthCheck)
	}
	if got.StickySession == nil || !got.StickySession.Enabled || got.StickySession.Method != "cookie" {
		return fmt.Errorf("sticky session mismatch: got %+v", got.StickySession)
	}
	if got.Gzip == nil || !got.Gzip.Enabled {
		return fmt.Errorf("gzip mismatch: got %+v", got.Gzip)
	}
	if got.BackendHttpKeepAlive == nil || got.BackendHttpKeepAlive.Mode != types.ProxyLBBackendHttpKeepAlive.Aggressive {
		return fmt.Errorf("backend keep-alive mismatch: got %+v", got.BackendHttpKeepAlive)
	}
	if got.ProxyProtocol == nil || !got.ProxyProtocol.Enabled {
		return fmt.Errorf("proxy protocol mismatch: got %+v", got.ProxyProtocol)
	}
	if got.Timeout == nil || got.Timeout.InactiveSec != req.Timeout.InactiveSec {
		return fmt.Errorf("timeout mismatch: expected %d, got %+v", req.Timeout.InactiveSec, got.Timeout)
	}
	if got.OriginGuard == nil || got.OriginGuard.Token != req.OriginGuard.Token {
		return errors.New("origin guard token mismatch")
	}
	if got.StrictRule == nil || !got.StrictRule.Enabled {
		return fmt.Errorf("strict rule mismatch: got %+v", got.StrictRule)
	}
	if req.SorryServer != nil && (got.SorryServer == nil || got.SorryServer.IPAddress != req.SorryServer.IPAddress) {
		return fmt.Errorf("sorry server mismatch: expected %+v, got %+v", req.SorryServer, got.SorryServer)
	}
	return nil
}

// runCertSuite verifies SetCertificates, GetCertificates, DeleteCertificates, and optional RenewLetsEncryptCert.
func (r *Runner) runCertSuite(ctx context.Context, report *domain.SuiteReport) {
	suite := domain.SuiteCert
	name := r.resourceName("cert")
	var created *iaas.ProxyLB

	defer func() {
		if created != nil {
			r.cleanupResource(ctx, created.ID, report.HasFailures())
		}
	}()

	if !r.runStep(report, suite, "CreateForCert", func() (string, error) {
		req := r.baseCreateRequest(name, "Certificate API test")
		req.BindPorts = append(req.BindPorts, &iaas.ProxyLBBindPort{
			ProxyMode:    types.ProxyLBProxyModes.HTTPS,
			Port:         443,
			SupportHTTP2: true,
			SSLPolicy:    "TLS-1-3-2021-06",
		})
		res, err := r.api.Create(ctx, req)
		if err != nil {
			return "", err
		}
		created = res
		report.AddCreatedResourceID(res.ID.String())
		return fmt.Sprintf("id=%s", res.ID), nil
	}) {
		return
	}

	var bundle *certutil.Bundle
	if !r.runStep(report, suite, "PrepareCertificate", func() (string, error) {
		if r.cfg.CertPEM != "" && r.cfg.KeyPEM != "" {
			bundle = &certutil.Bundle{
				ServerCertificate:       r.cfg.CertPEM,
				IntermediateCertificate: r.cfg.IntermediatePEM,
				PrivateKey:              r.cfg.KeyPEM,
				CommonName:              r.cfg.CertCommonName,
			}
			return "loaded user-provided PEM certificate", nil
		}
		gen, err := certutil.GenerateSelfSigned(r.cfg.CertCommonName, 48*time.Hour)
		if err != nil {
			return "", err
		}
		bundle = gen
		return fmt.Sprintf("generated ephemeral RSA-2048 self-signed cert (cn=%s)", bundle.CommonName), nil
	}) {
		return
	}

	if r.runStep(report, suite, "SetCertificates", func() (string, error) {
		setReq := &iaas.ProxyLBSetCertificatesRequest{
			PrimaryCerts: &iaas.ProxyLBPrimaryCert{
				ServerCertificate:       bundle.ServerCertificate,
				IntermediateCertificate: bundle.IntermediateCertificate,
				PrivateKey:              bundle.PrivateKey,
			},
		}
		certs, err := r.api.SetCertificates(ctx, created.ID, setReq)
		if err != nil {
			return "", err
		}
		if certs == nil || certs.PrimaryCert == nil {
			return "", errors.New("SetCertificates returned nil PrimaryCert")
		}
		if strings.TrimSpace(certs.PrimaryCert.ServerCertificate) == "" {
			return "", errors.New("SetCertificates returned empty ServerCertificate")
		}
		return fmt.Sprintf("cn=%s expires=%s",
			certs.PrimaryCert.CertificateCommonName,
			certs.PrimaryCert.CertificateEndDate.Format(time.RFC3339),
		), nil
	}) {
		r.runStep(report, suite, "GetCertificates", func() (string, error) {
			certs, err := r.api.GetCertificates(ctx, created.ID)
			if err != nil {
				return "", err
			}
			if certs == nil || certs.PrimaryCert == nil {
				return "", errors.New("GetCertificates returned nil PrimaryCert")
			}
			if strings.TrimSpace(certs.PrimaryCert.ServerCertificate) == "" {
				return "", errors.New("GetCertificates returned empty ServerCertificate")
			}
			return fmt.Sprintf("cn=%s expires=%s",
				certs.PrimaryCert.CertificateCommonName,
				certs.PrimaryCert.CertificateEndDate.Format(time.RFC3339),
			), nil
		})

		r.runStep(report, suite, "DeleteCertificates", func() (string, error) {
			if err := r.api.DeleteCertificates(ctx, created.ID); err != nil {
				return "", err
			}
			return "deleted primary certificate", nil
		})
	}

	if !r.cfg.EnableLetsEncrypt {
		r.skipStep(report, suite, "RenewLetsEncryptCert", "skipped (set ELB_TEST_ENABLE_LETSENCRYPT=true with DNS CNAME to run)")
		return
	}

	r.runStep(report, suite, "RenewLetsEncryptCert", func() (string, error) {
		acme := &iaas.ProxyLBACMESetting{
			CommonName: r.cfg.LetsEncryptCommonName,
			Enabled:    true,
		}
		if r.cfg.LetsEncryptAltName != "" {
			acme.SubjectAltNames = []string{r.cfg.LetsEncryptAltName}
		}
		if _, err := r.api.UpdateSettings(ctx, created.ID, &iaas.ProxyLBUpdateSettingsRequest{
			HealthCheck: created.HealthCheck,
			BindPorts:   created.BindPorts,
			LetsEncrypt: acme,
			Timeout:     created.Timeout,
		}); err != nil {
			return "", fmt.Errorf("failed to enable ACME settings: %w", err)
		}
		if err := r.api.RenewLetsEncryptCert(ctx, created.ID); err != nil {
			return "", err
		}
		return fmt.Sprintf("triggered Let's Encrypt renewal for cn=%s", r.cfg.LetsEncryptCommonName), nil
	})
}

// runMonitorSuite verifies HealthStatus and MonitorConnection APIs.
func (r *Runner) runMonitorSuite(ctx context.Context, report *domain.SuiteReport) {
	suite := domain.SuiteMonitor
	name := r.resourceName("monitor")
	var created *iaas.ProxyLB

	defer func() {
		if created != nil {
			r.cleanupResource(ctx, created.ID, report.HasFailures())
		}
	}()

	if !r.runStep(report, suite, "CreateForMonitor", func() (string, error) {
		req := r.baseCreateRequest(name, "Health and monitoring API test")
		if r.cfg.Server1IP != "" {
			req.Servers = []*iaas.ProxyLBServer{
				{
					IPAddress: r.cfg.Server1IP,
					Port:      80,
					Enabled:   true,
				},
			}
		}
		res, err := r.api.Create(ctx, req)
		if err != nil {
			return "", err
		}
		created = res
		report.AddCreatedResourceID(res.ID.String())
		return fmt.Sprintf("id=%s", res.ID), nil
	}) {
		return
	}

	r.runStep(report, suite, "HealthStatus", func() (string, error) {
		status, err := r.api.HealthStatus(ctx, created.ID)
		if err != nil {
			return "", err
		}
		if status == nil {
			return "", errors.New("HealthStatus returned nil")
		}
		return fmt.Sprintf("current_vip=%s active_conn=%d cps=%.2f servers=%d",
			status.CurrentVIP, status.ActiveConn, status.CPS, len(status.Servers)), nil
	})

	r.runStep(report, suite, "MonitorConnection", func() (string, error) {
		end := r.nowFn().UTC().Truncate(time.Second)
		start := end.Add(-1 * time.Hour)
		activity, err := r.api.MonitorConnection(ctx, created.ID, &iaas.MonitorCondition{
			Start: start,
			End:   end,
		})
		if err != nil {
			return "", err
		}
		if activity == nil {
			return "", errors.New("MonitorConnection returned nil")
		}
		return fmt.Sprintf("datapoints=%d window=%s..%s",
			len(activity.Values), start.Format(time.RFC3339), end.Format(time.RFC3339)), nil
	})
}

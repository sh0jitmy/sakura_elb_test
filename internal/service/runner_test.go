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
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sh0jitmy/sakura_elb_test/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// memoryProxyLBAPI is a goroutine-safe, per-test isolated in-memory implementation of iaas.ProxyLBAPI.
type memoryProxyLBAPI struct {
	mu          sync.Mutex
	nextID      int64
	items       map[types.ID]*iaas.ProxyLB
	certs       map[types.ID]*iaas.ProxyLBCertificates
	failOn      map[string]error
	deleteCount int
}

func newMemoryProxyLBAPI() *memoryProxyLBAPI {
	return &memoryProxyLBAPI{
		nextID: 112233445500,
		items:  make(map[types.ID]*iaas.ProxyLB),
		certs:  make(map[types.ID]*iaas.ProxyLBCertificates),
		failOn: make(map[string]error),
	}
}

func notFoundErr(id types.ID) error {
	u, _ := url.Parse(fmt.Sprintf("https://secure.sakura.ad.jp/cloud/zone/is1a/api/cloud/1.1/commonserviceitem/%s", id))
	return iaas.NewAPIError("GET", u, http.StatusNotFound, &iaas.APIErrorResponse{
		IsFatal:      true,
		ErrorCode:    "not_found",
		ErrorMessage: "resource not found",
	})
}

func cloneProxyLB(src *iaas.ProxyLB) *iaas.ProxyLB {
	if src == nil {
		return nil
	}
	cp := *src
	cp.Tags = append(types.Tags(nil), src.Tags...)
	return &cp
}

func (m *memoryProxyLBAPI) Find(_ context.Context, _ *iaas.FindCondition) (*iaas.ProxyLBFindResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["Find"]; err != nil {
		return nil, err
	}
	res := make([]*iaas.ProxyLB, 0, len(m.items))
	for _, lb := range m.items {
		res = append(res, cloneProxyLB(lb))
	}
	return &iaas.ProxyLBFindResult{
		Total:    len(res),
		Count:    len(res),
		ProxyLBs: res,
	}, nil
}

func (m *memoryProxyLBAPI) Create(_ context.Context, param *iaas.ProxyLBCreateRequest) (*iaas.ProxyLB, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["Create"]; err != nil {
		return nil, err
	}
	m.nextID++
	id := types.ID(m.nextID)
	now := time.Now().UTC()
	lb := &iaas.ProxyLB{
		ID:                   id,
		Name:                 param.Name,
		Description:          param.Description,
		Tags:                 append(types.Tags(nil), param.Tags...),
		Availability:         types.Availabilities.Available,
		CreatedAt:            now,
		ModifiedAt:           now,
		Plan:                 param.Plan,
		Region:               param.Region,
		HealthCheck:          param.HealthCheck,
		SorryServer:          param.SorryServer,
		BindPorts:            param.BindPorts,
		Servers:              param.Servers,
		Rules:                param.Rules,
		LetsEncrypt:          param.LetsEncrypt,
		StickySession:        param.StickySession,
		Gzip:                 param.Gzip,
		BackendHttpKeepAlive: param.BackendHttpKeepAlive,
		ProxyProtocol:        param.ProxyProtocol,
		Syslog:               param.Syslog,
		OriginGuard:          param.OriginGuard,
		StrictRule:           param.StrictRule,
		Timeout:              param.Timeout,
		UseVIPFailover:       param.UseVIPFailover,
		SettingsHash:         "hash-v1",
		FQDN:                 fmt.Sprintf("elb-%d.proxylb.sakura.ne.jp", id),
		VirtualIPAddress:     "203.0.113.100",
		ProxyNetworks:        []string{"203.0.113.0/24"},
	}
	m.items[id] = lb
	return cloneProxyLB(lb), nil
}

func (m *memoryProxyLBAPI) Read(_ context.Context, id types.ID) (*iaas.ProxyLB, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["Read"]; err != nil {
		return nil, err
	}
	lb, ok := m.items[id]
	if !ok {
		return nil, notFoundErr(id)
	}
	return cloneProxyLB(lb), nil
}

func (m *memoryProxyLBAPI) Update(_ context.Context, id types.ID, param *iaas.ProxyLBUpdateRequest) (*iaas.ProxyLB, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["Update"]; err != nil {
		return nil, err
	}
	lb, ok := m.items[id]
	if !ok {
		return nil, notFoundErr(id)
	}
	lb.Name = param.Name
	lb.Description = param.Description
	lb.Tags = append(types.Tags(nil), param.Tags...)
	lb.HealthCheck = param.HealthCheck
	lb.SorryServer = param.SorryServer
	lb.BindPorts = param.BindPorts
	lb.Servers = param.Servers
	lb.Rules = param.Rules
	lb.LetsEncrypt = param.LetsEncrypt
	lb.StickySession = param.StickySession
	lb.Gzip = param.Gzip
	lb.BackendHttpKeepAlive = param.BackendHttpKeepAlive
	lb.ProxyProtocol = param.ProxyProtocol
	lb.Syslog = param.Syslog
	lb.OriginGuard = param.OriginGuard
	lb.StrictRule = param.StrictRule
	lb.Timeout = param.Timeout
	lb.ModifiedAt = time.Now().UTC()
	lb.SettingsHash = "hash-v2"
	return cloneProxyLB(lb), nil
}

func (m *memoryProxyLBAPI) UpdateSettings(_ context.Context, id types.ID, param *iaas.ProxyLBUpdateSettingsRequest) (*iaas.ProxyLB, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["UpdateSettings"]; err != nil {
		return nil, err
	}
	lb, ok := m.items[id]
	if !ok {
		return nil, notFoundErr(id)
	}
	lb.HealthCheck = param.HealthCheck
	lb.SorryServer = param.SorryServer
	lb.BindPorts = param.BindPorts
	lb.Servers = param.Servers
	lb.Rules = param.Rules
	lb.LetsEncrypt = param.LetsEncrypt
	lb.StickySession = param.StickySession
	lb.Gzip = param.Gzip
	lb.BackendHttpKeepAlive = param.BackendHttpKeepAlive
	lb.ProxyProtocol = param.ProxyProtocol
	lb.Syslog = param.Syslog
	lb.OriginGuard = param.OriginGuard
	lb.StrictRule = param.StrictRule
	lb.Timeout = param.Timeout
	lb.ModifiedAt = time.Now().UTC()
	lb.SettingsHash = "hash-v3"
	return cloneProxyLB(lb), nil
}

func (m *memoryProxyLBAPI) Delete(_ context.Context, id types.ID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["Delete"]; err != nil {
		return err
	}
	if _, ok := m.items[id]; !ok {
		return notFoundErr(id)
	}
	delete(m.items, id)
	delete(m.certs, id)
	m.deleteCount++
	return nil
}

func (m *memoryProxyLBAPI) ChangePlan(_ context.Context, id types.ID, param *iaas.ProxyLBChangePlanRequest) (*iaas.ProxyLB, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["ChangePlan"]; err != nil {
		return nil, err
	}
	lb, ok := m.items[id]
	if !ok {
		return nil, notFoundErr(id)
	}
	lb.Plan = types.ProxyLBPlanFromServiceClass(param.ServiceClass)
	return cloneProxyLB(lb), nil
}

func (m *memoryProxyLBAPI) GetCertificates(_ context.Context, id types.ID) (*iaas.ProxyLBCertificates, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["GetCertificates"]; err != nil {
		return nil, err
	}
	if _, ok := m.items[id]; !ok {
		return nil, notFoundErr(id)
	}
	cert, ok := m.certs[id]
	if !ok {
		return nil, notFoundErr(id)
	}
	return cert, nil
}

func (m *memoryProxyLBAPI) SetCertificates(_ context.Context, id types.ID, param *iaas.ProxyLBSetCertificatesRequest) (*iaas.ProxyLBCertificates, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["SetCertificates"]; err != nil {
		return nil, err
	}
	if _, ok := m.items[id]; !ok {
		return nil, notFoundErr(id)
	}
	cert := &iaas.ProxyLBCertificates{
		PrimaryCert: &iaas.ProxyLBPrimaryCert{
			ServerCertificate:       param.PrimaryCerts.ServerCertificate,
			IntermediateCertificate: param.PrimaryCerts.IntermediateCertificate,
			PrivateKey:              param.PrimaryCerts.PrivateKey,
			CertificateCommonName:   "elb-test.example.com",
			CertificateEndDate:      time.Now().UTC().Add(48 * time.Hour),
		},
	}
	m.certs[id] = cert
	return cert, nil
}

func (m *memoryProxyLBAPI) DeleteCertificates(_ context.Context, id types.ID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["DeleteCertificates"]; err != nil {
		return err
	}
	if _, ok := m.items[id]; !ok {
		return notFoundErr(id)
	}
	delete(m.certs, id)
	return nil
}

func (m *memoryProxyLBAPI) RenewLetsEncryptCert(_ context.Context, id types.ID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["RenewLetsEncryptCert"]; err != nil {
		return err
	}
	if _, ok := m.items[id]; !ok {
		return notFoundErr(id)
	}
	return nil
}

func (m *memoryProxyLBAPI) HealthStatus(_ context.Context, id types.ID) (*iaas.ProxyLBHealth, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["HealthStatus"]; err != nil {
		return nil, err
	}
	lb, ok := m.items[id]
	if !ok {
		return nil, notFoundErr(id)
	}
	servers := make([]*iaas.LoadBalancerServerStatus, 0, len(lb.Servers))
	for _, s := range lb.Servers {
		servers = append(servers, &iaas.LoadBalancerServerStatus{
			IPAddress:  s.IPAddress,
			Port:       types.StringNumber(s.Port),
			Status:     types.ServerInstanceStatuses.Up,
			ActiveConn: 5,
			CPS:        2,
		})
	}
	return &iaas.ProxyLBHealth{
		ActiveConn: 10,
		CPS:        4.5,
		CurrentVIP: lb.VirtualIPAddress,
		Servers:    servers,
	}, nil
}

func (m *memoryProxyLBAPI) MonitorConnection(_ context.Context, id types.ID, _ *iaas.MonitorCondition) (*iaas.ConnectionActivity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.failOn["MonitorConnection"]; err != nil {
		return nil, err
	}
	if _, ok := m.items[id]; !ok {
		return nil, notFoundErr(id)
	}
	return &iaas.ConnectionActivity{
		Values: []*iaas.MonitorConnectionValue{
			{
				Time:              time.Now().UTC().Add(-5 * time.Minute),
				ActiveConnections: 12,
				ConnectionsPerSec: 3.5,
			},
			{
				Time:              time.Now().UTC(),
				ActiveConnections: 20,
				ConnectionsPerSec: 6.2,
			},
		},
	}, nil
}

func discardLogger() *slog.Logger {
	return slog.New(NewSecureJSONHandler(io.Discard, slog.LevelDebug))
}

func TestNewRunner_Validation(t *testing.T) {
	t.Parallel()

	_, err := NewRunner(nil, domain.DefaultTestConfig(), nil)
	require.Error(t, err)

	badCfg := domain.DefaultTestConfig()
	badCfg.Region = "unknown"
	_, err = NewRunner(newMemoryProxyLBAPI(), badCfg, nil)
	require.Error(t, err)
}

func TestRunner_RunAllSuitesSuccess(t *testing.T) {
	t.Parallel()

	mockAPI := newMemoryProxyLBAPI()
	cfg := domain.DefaultTestConfig()
	cfg.SorryServerIP = "203.0.113.10"
	cfg.Server1IP = "203.0.113.11"
	cfg.Server2IP = "203.0.113.12"
	cfg.EnableLetsEncrypt = true
	cfg.LetsEncryptCommonName = "le.example.com"
	cfg.LetsEncryptAltName = "alt.example.com"

	runner, err := NewRunner(mockAPI, cfg, discardLogger())
	require.NoError(t, err)

	report, err := runner.Run(context.Background(), domain.SuiteAll)
	require.NoError(t, err)
	require.NotNil(t, report)
	assert.False(t, report.HasFailures(), report.FormatSummary())
	assert.Equal(t, 0, report.Failed)
	assert.Equal(t, 0, report.Skipped)
	assert.GreaterOrEqual(t, report.Passed, 18)
	assert.Len(t, report.CreatedResourceIDs, 4)

	// Verify all test resources were automatically cleaned up.
	mockAPI.mu.Lock()
	remaining := len(mockAPI.items)
	mockAPI.mu.Unlock()
	assert.Equal(t, 0, remaining)
}

func TestRunner_SkipOptionsAndInvalidSuite(t *testing.T) {
	t.Parallel()

	mockAPI := newMemoryProxyLBAPI()
	cfg := domain.DefaultTestConfig()
	cfg.SkipPlanChange = true
	cfg.EnableLetsEncrypt = false

	runner, err := NewRunner(mockAPI, cfg, nil)
	require.NoError(t, err)

	_, err = runner.Run(context.Background(), domain.SuiteName("invalid"))
	require.Error(t, err)

	report, err := runner.Run(context.Background(), "")
	require.NoError(t, err)
	assert.False(t, report.HasFailures())
	assert.Equal(t, 2, report.Skipped)
}

func TestRunner_ErrorHandlingAndKeepOnFailure(t *testing.T) {
	t.Parallel()

	t.Run("failure triggers cleanup by default", func(t *testing.T) {
		t.Parallel()
		mockAPI := newMemoryProxyLBAPI()
		mockAPI.failOn["UpdateSettings"] = errors.New("api error 500")

		runner, err := NewRunner(mockAPI, domain.DefaultTestConfig(), discardLogger())
		require.NoError(t, err)

		report, err := runner.Run(context.Background(), domain.SuiteSettings)
		require.NoError(t, err)
		assert.True(t, report.HasFailures())

		mockAPI.mu.Lock()
		remaining := len(mockAPI.items)
		mockAPI.mu.Unlock()
		assert.Equal(t, 0, remaining)
	})

	t.Run("keep on failure retains ELB resource", func(t *testing.T) {
		t.Parallel()
		mockAPI := newMemoryProxyLBAPI()
		mockAPI.failOn["HealthStatus"] = errors.New("backend unavailable")

		cfg := domain.DefaultTestConfig()
		cfg.KeepOnFailure = true

		runner, err := NewRunner(mockAPI, cfg, discardLogger())
		require.NoError(t, err)

		report, err := runner.Run(context.Background(), domain.SuiteMonitor)
		require.NoError(t, err)
		assert.True(t, report.HasFailures())

		mockAPI.mu.Lock()
		remaining := len(mockAPI.items)
		mockAPI.mu.Unlock()
		assert.Equal(t, 1, remaining)
	})

	t.Run("cert suite handles user-provided PEM and SetCertificates failure", func(t *testing.T) {
		t.Parallel()
		mockAPI := newMemoryProxyLBAPI()
		mockAPI.failOn["SetCertificates"] = errors.New("invalid pem")

		cfg := domain.DefaultTestConfig()
		cfg.CertPEM = "-----BEGIN CERTIFICATE-----\ndummy\n-----END CERTIFICATE-----"
		cfg.KeyPEM = "-----BEGIN RSA PRIVATE KEY-----\ndummy\n-----END RSA PRIVATE KEY-----"

		runner, err := NewRunner(mockAPI, cfg, discardLogger())
		require.NoError(t, err)

		report, err := runner.Run(context.Background(), domain.SuiteCert)
		require.NoError(t, err)
		assert.True(t, report.HasFailures())
	})
}

func TestManager_ListInspectCleanup(t *testing.T) {
	t.Parallel()

	mockAPI := newMemoryProxyLBAPI()
	ctx := context.Background()

	lb1, err := mockAPI.Create(ctx, &iaas.ProxyLBCreateRequest{
		Name:   "sakura-elb-test-001",
		Tags:   types.Tags{"sakura-elb-test"},
		Plan:   types.ProxyLBPlans.CPS100,
		Region: types.ProxyLBRegions.IS1,
	})
	require.NoError(t, err)
	_, err = mockAPI.SetCertificates(ctx, lb1.ID, &iaas.ProxyLBSetCertificatesRequest{
		PrimaryCerts: &iaas.ProxyLBPrimaryCert{
			ServerCertificate: "cert",
			PrivateKey:        "secret-key",
		},
	})
	require.NoError(t, err)

	lb2, err := mockAPI.Create(ctx, &iaas.ProxyLBCreateRequest{
		Name:   "prod-elb-001",
		Tags:   types.Tags{"production"},
		Plan:   types.ProxyLBPlans.CPS500,
		Region: types.ProxyLBRegions.TK1,
	})
	require.NoError(t, err)

	_, err = NewManager(nil, nil)
	require.Error(t, err)

	mgr, err := NewManager(mockAPI, discardLogger())
	require.NoError(t, err)

	// List all vs filtered
	all, err := mgr.List(ctx, "", "")
	require.NoError(t, err)
	assert.Len(t, all, 2)

	filtered, err := mgr.List(ctx, "sakura-elb-test", "sakura-elb-test-")
	require.NoError(t, err)
	require.Len(t, filtered, 1)
	assert.Equal(t, lb1.ID.String(), filtered[0].ID)

	// Inspect with certificate
	insp, err := mgr.Inspect(ctx, lb1.ID)
	require.NoError(t, err)
	assert.Equal(t, lb1.Name, insp.Summary.Name)
	require.NotNil(t, insp.Health)
	require.NotNil(t, insp.Certificate)
	assert.Equal(t, "elb-test.example.com", insp.Certificate.CommonName)
	assert.Equal(t, 2, insp.MonitorDatapoints)

	// Inspect without certificate
	insp2, err := mgr.Inspect(ctx, lb2.ID)
	require.NoError(t, err)
	assert.True(t, insp2.CertificateNotFound)
	assert.Nil(t, insp2.Certificate)

	// Inspect empty ID error
	_, err = mgr.Inspect(ctx, types.ID(0))
	require.Error(t, err)

	// Cleanup safety guard
	_, err = mgr.Cleanup(ctx, "", "", false)
	require.Error(t, err)

	// Cleanup dry-run
	dryRes, err := mgr.Cleanup(ctx, "sakura-elb-test", "sakura-elb-test-", true)
	require.NoError(t, err)
	assert.True(t, dryRes.DryRun)
	assert.Len(t, dryRes.Matched, 1)
	assert.Empty(t, dryRes.Deleted)

	// Cleanup execute
	execRes, err := mgr.Cleanup(ctx, "sakura-elb-test", "sakura-elb-test-", false)
	require.NoError(t, err)
	assert.False(t, execRes.DryRun)
	assert.Len(t, execRes.Deleted, 1)
	assert.Empty(t, execRes.Errors)

	// Production ELB must remain untouched
	remaining, err := mgr.List(ctx, "", "")
	require.NoError(t, err)
	require.Len(t, remaining, 1)
	assert.Equal(t, lb2.ID.String(), remaining[0].ID)
}

func TestSecureJSONHandler_RedactsSensitiveFields(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	handler := NewSecureJSONHandler(&buf, slog.LevelDebug).
		WithAttrs([]slog.Attr{slog.String("access_token", "top-secret-token")}).
		WithGroup("auth")
	logger := slog.New(handler)

	logger.Info("testing redaction",
		slog.String("private_key", "-----BEGIN RSA PRIVATE KEY-----"),
		slog.String("origin_guard_token", "guard-secret"),
		slog.String("elb_name", "sakura-elb-test-1"),
		slog.Group("nested",
			slog.String("secret", "nested-secret"),
			slog.String("region", "is1"),
		),
	)

	out := buf.String()
	assert.NotContains(t, out, "top-secret-token")
	assert.NotContains(t, out, "BEGIN RSA PRIVATE KEY")
	assert.NotContains(t, out, "guard-secret")
	assert.NotContains(t, out, "nested-secret")
	assert.Contains(t, out, redactedValue)
	assert.Contains(t, out, "sakura-elb-test-1")
	assert.Contains(t, out, `"region":"is1"`)
}

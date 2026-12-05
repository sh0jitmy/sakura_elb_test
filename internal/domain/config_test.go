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

package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestParseSuiteName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		input   string
		want    SuiteName
		wantErr bool
	}{
		{name: "empty defaults to all", input: "", want: SuiteAll},
		{name: "all", input: "ALL", want: SuiteAll},
		{name: "crud", input: "crud", want: SuiteCRUD},
		{name: "settings", input: " settings ", want: SuiteSettings},
		{name: "cert", input: "cert", want: SuiteCert},
		{name: "monitor", input: "monitor", want: SuiteMonitor},
		{name: "invalid", input: "unknown", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseSuiteName(tc.input)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTestConfigFromLookup(t *testing.T) {
	t.Parallel()

	t.Run("valid environment overrides", func(t *testing.T) {
		t.Parallel()
		env := map[string]string{
			"ELB_TEST_NAME_PREFIX":        "my-elb",
			"ELB_TEST_TAG":                "my-tag",
			"ELB_TEST_REGION":             "TK1",
			"ELB_TEST_PLAN":               "500",
			"ELB_TEST_UPGRADE_PLAN":       "1000",
			"ELB_TEST_SKIP_PLAN_CHANGE":   "true",
			"ELB_TEST_USE_VIP_FAILOVER":   "true",
			"ELB_TEST_SERVER0":            "203.0.113.10",
			"SAKURACLOUD_PROXYLB_SERVER1": "203.0.113.11",
			"ELB_TEST_SERVER2":            "203.0.113.12",
			"ELB_TEST_SYSLOG_SERVER":      "203.0.113.20",
			"ELB_TEST_SYSLOG_PORT":        "1514",
			"ELB_TEST_CERT_CN":            "custom.example.com",
			"ELB_TEST_ENABLE_LETSENCRYPT": "true",
			"ELB_TEST_LETSENCRYPT_CN":     "le.example.com",
			"ELB_TEST_LETSENCRYPT_ALT":    "alt.example.com",
			"ELB_TEST_TIMEOUT":            "5m",
			"ELB_TEST_KEEP_ON_FAILURE":    "true",
		}
		lookup := func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		}

		cfg, err := TestConfigFromLookup(lookup)
		require.NoError(t, err)
		require.NoError(t, cfg.Validate())
		assert.Equal(t, "my-elb", cfg.NamePrefix)
		assert.Equal(t, "my-tag", cfg.Tag)
		assert.Equal(t, "tk1", cfg.Region)
		assert.Equal(t, 500, cfg.Plan)
		assert.Equal(t, 1000, cfg.UpgradePlan)
		assert.True(t, cfg.SkipPlanChange)
		assert.True(t, cfg.UseVIPFailover)
		assert.Equal(t, "203.0.113.10", cfg.SorryServerIP)
		assert.Equal(t, "203.0.113.11", cfg.Server1IP)
		assert.Equal(t, "203.0.113.12", cfg.Server2IP)
		assert.Equal(t, "203.0.113.20", cfg.SyslogServerIP)
		assert.Equal(t, 1514, cfg.SyslogPort)
		assert.Equal(t, "custom.example.com", cfg.CertCommonName)
		assert.True(t, cfg.EnableLetsEncrypt)
		assert.Equal(t, "le.example.com", cfg.LetsEncryptCommonName)
		assert.Equal(t, "alt.example.com", cfg.LetsEncryptAltName)
		assert.Equal(t, 5*time.Minute, cfg.Timeout)
		assert.True(t, cfg.KeepOnFailure)
		assert.True(t, cfg.HasBackendServers())
	})

	t.Run("invalid numeric or bool values", func(t *testing.T) {
		t.Parallel()
		badCases := []map[string]string{
			{"ELB_TEST_PLAN": "abc"},
			{"ELB_TEST_UPGRADE_PLAN": "xyz"},
			{"ELB_TEST_SKIP_PLAN_CHANGE": "maybe"},
			{"ELB_TEST_USE_VIP_FAILOVER": "nope"},
			{"ELB_TEST_SYSLOG_PORT": "bad"},
			{"ELB_TEST_ENABLE_LETSENCRYPT": "invalid"},
			{"ELB_TEST_TIMEOUT": "not-a-duration"},
			{"ELB_TEST_KEEP_ON_FAILURE": "not-a-bool"},
		}
		for _, env := range badCases {
			_, err := TestConfigFromLookup(func(k string) (string, bool) {
				v, ok := env[k]
				return v, ok
			})
			require.Error(t, err)
		}
	})
}

func TestTestConfig_Validate(t *testing.T) {
	t.Parallel()

	t.Run("default config is valid", func(t *testing.T) {
		t.Parallel()
		cfg := DefaultTestConfig()
		require.NoError(t, cfg.Validate())
		assert.False(t, cfg.HasBackendServers())
	})

	t.Run("invalid fields produce errors", func(t *testing.T) {
		t.Parallel()
		cfg := TestConfig{
			NamePrefix:        "",
			Tag:               "",
			Region:            "invalid",
			Plan:              999,
			UpgradePlan:       888,
			Timeout:           0,
			SyslogPort:        70000,
			Server1IP:         "not-an-ip",
			Server2IP:         "2001:db8::1",
			CertPEM:           "only-cert",
			EnableLetsEncrypt: true,
		}
		err := cfg.Validate()
		require.Error(t, err)
		require.ErrorContains(t, err, "name prefix")
		require.ErrorContains(t, err, "tag")
		require.ErrorContains(t, err, "region")
		require.ErrorContains(t, err, "invalid plan")
		require.ErrorContains(t, err, "invalid upgrade plan")
		require.ErrorContains(t, err, "timeout")
		require.ErrorContains(t, err, "syslog port")
		require.ErrorContains(t, err, "IPv4")
		require.ErrorContains(t, err, "cert_pem")
		require.ErrorContains(t, err, "lets_encrypt_common_name")
	})
}

func TestSuiteReport(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	report := NewSuiteReport(SuiteAll, "is1", start)
	report.AddCreatedResourceID("")
	report.AddCreatedResourceID("123456789012")
	report.AddStep(StepResult{Suite: SuiteCRUD, Name: "Create", Status: StatusPassed, DurationMs: 50, Detail: "id=123456789012"})
	report.AddStep(StepResult{Suite: SuiteCert, Name: "RenewLetsEncryptCert", Status: StatusSkipped, Detail: "disabled"})
	report.AddStep(StepResult{Suite: SuiteMonitor, Name: "HealthStatus", Status: StatusFailed, DurationMs: 25, Error: "timeout"})
	report.Finalize(start.Add(2 * time.Second))

	assert.Equal(t, 1, report.Passed)
	assert.Equal(t, 1, report.Failed)
	assert.Equal(t, 1, report.Skipped)
	assert.Equal(t, int64(2000), report.DurationMs)
	assert.True(t, report.HasFailures())
	assert.Equal(t, []string{"123456789012"}, report.CreatedResourceIDs)

	summary := report.FormatSummary()
	assert.Contains(t, summary, "[PASS]")
	assert.Contains(t, summary, "[SKIP]")
	assert.Contains(t, summary, "[FAIL]")
	assert.Contains(t, summary, "error: timeout")
}

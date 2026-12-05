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

package acceptance

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sh0jitmy/sakura_elb_test/internal/client"
	"github.com/sh0jitmy/sakura_elb_test/internal/domain"
	"github.com/sh0jitmy/sakura_elb_test/internal/service"
	"github.com/stretchr/testify/require"
)

func setupAcceptanceRunner(t *testing.T) (*service.Runner, domain.TestConfig) {
	t.Helper()

	if os.Getenv("TESTACC") == "" {
		t.Skip("Skipping real Sakura Cloud API acceptance test (set TESTACC=1 to run)")
	}

	useFake := os.Getenv("ELB_TEST_USE_FAKE") == "1" || os.Getenv("ELB_TEST_USE_FAKE") == "true"
	if !useFake && !client.HasAuthEnv(os.LookupEnv) {
		t.Skip("Skipping acceptance test: no Sakura Cloud credentials found (set SAKURA_PROFILE or SAKURA_ACCESS_TOKEN/SAKURA_ACCESS_TOKEN_SECRET)")
	}

	cfg, err := domain.TestConfigFromEnv()
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())

	api, err := client.NewProxyLBAPI(client.Options{
		UseFake: useFake,
	})
	require.NoError(t, err)

	logger := slog.New(service.NewSecureJSONHandler(os.Stderr, slog.LevelInfo))
	runner, err := service.NewRunner(api, cfg, logger)
	require.NoError(t, err)

	return runner, cfg
}

func runAcceptanceSuite(t *testing.T, suite domain.SuiteName) {
	t.Helper()

	runner, cfg := setupAcceptanceRunner(t)
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	report, err := runner.Run(ctx, suite)
	require.NoError(t, err)
	t.Log("\n" + report.FormatSummary())
	require.False(t, report.HasFailures(), "Enhanced Load Balancer API suite %s had %d failure(s)", suite, report.Failed)
}

func TestProxyLB_Acceptance_CRUD(t *testing.T) {
	t.Parallel()
	runAcceptanceSuite(t, domain.SuiteCRUD)
}

func TestProxyLB_Acceptance_DetailedSettings(t *testing.T) {
	t.Parallel()
	runAcceptanceSuite(t, domain.SuiteSettings)
}

func TestProxyLB_Acceptance_Certificates(t *testing.T) {
	t.Parallel()
	runAcceptanceSuite(t, domain.SuiteCert)
}

func TestProxyLB_Acceptance_HealthAndMonitoring(t *testing.T) {
	t.Parallel()
	runAcceptanceSuite(t, domain.SuiteMonitor)
}

// Verify compile-time interface satisfaction for real SDK client.
var _ iaas.ProxyLBAPI = (*iaas.ProxyLBOp)(nil)

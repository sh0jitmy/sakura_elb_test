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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/fake"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sh0jitmy/sakura_elb_test/internal/client"
	"github.com/sh0jitmy/sakura_elb_test/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// TestCLI_RunListInspectCleanup exercises CLI commands sequentially because
// urfave/cli/v2 mutates its package-global HelpFlag during App.RunContext.
func TestCLI_RunListInspectCleanup(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fakeAPI := fake.NewProxyLBOp()
	factory := func(_ client.Options) (iaas.ProxyLBAPI, error) {
		return fakeAPI, nil
	}

	// 1. run suite with json output
	var runOut, runErr bytes.Buffer
	err := newCLIApp(&runOut, &runErr, factory).RunContext(ctx, []string{
		"sakura-elb-test",
		"--json",
		"run",
		"--suite", "monitor",
		"--prefix", "cli-test-monitor",
		"--tag", "cli-test-monitor",
	})
	require.NoError(t, err)

	var report domain.SuiteReport
	require.NoError(t, json.Unmarshal(runOut.Bytes(), &report))
	assert.False(t, report.HasFailures())
	assert.Equal(t, domain.SuiteMonitor, report.Suite)

	// 2. global flags forward client options cleanly
	var gotOpts client.Options
	capturingFactory := func(opts client.Options) (iaas.ProxyLBAPI, error) {
		gotOpts = opts
		return fakeAPI, nil
	}
	var flagOut, flagErr bytes.Buffer
	err = newCLIApp(&flagOut, &flagErr, capturingFactory).RunContext(ctx, []string{
		"sakura-elb-test",
		"--profile", "staging",
		"--api-root-url", "https://staging.example.com/cloud/zone",
		"--trace", "api",
		"--request-timeout", "30s",
		"list",
		"--tag", "nonexistent-tag",
	})
	require.NoError(t, err)
	assert.Equal(t, "staging", gotOpts.Profile)
	assert.Equal(t, "https://staging.example.com/cloud/zone", gotOpts.APIRootURL)
	assert.Equal(t, "api", gotOpts.TraceMode)
	assert.Equal(t, "30s", gotOpts.RequestTimeout.String())

	// 3. list, inspect, cleanup dry-run, and cleanup --force
	created, err := fakeAPI.Create(ctx, &iaas.ProxyLBCreateRequest{
		Name:   "cli-orphan-001",
		Tags:   types.Tags{"cli-orphan-tag"},
		Plan:   types.ProxyLBPlans.CPS100,
		Region: types.ProxyLBRegions.IS1,
	})
	require.NoError(t, err)

	var listOut, listErr bytes.Buffer
	err = newCLIApp(&listOut, &listErr, factory).RunContext(ctx, []string{
		"sakura-elb-test", "list", "--tag", "cli-orphan-tag", "--prefix", "cli-orphan-",
	})
	require.NoError(t, err)
	assert.Contains(t, listOut.String(), created.ID.String())

	var inspOut, inspErr bytes.Buffer
	err = newCLIApp(&inspOut, &inspErr, factory).RunContext(ctx, []string{
		"sakura-elb-test", "inspect", "--id", created.ID.String(),
	})
	require.NoError(t, err)
	assert.Contains(t, inspOut.String(), "cli-orphan-001")

	var dryOut, dryErr bytes.Buffer
	err = newCLIApp(&dryOut, &dryErr, factory).RunContext(ctx, []string{
		"sakura-elb-test", "cleanup", "--tag", "cli-orphan-tag", "--prefix", "cli-orphan-",
	})
	require.NoError(t, err)
	assert.Contains(t, dryOut.String(), "[DRY-RUN] Matched: 1, Deleted: 0")

	var forceOut, forceErr bytes.Buffer
	err = newCLIApp(&forceOut, &forceErr, factory).RunContext(ctx, []string{
		"sakura-elb-test", "cleanup", "--tag", "cli-orphan-tag", "--prefix", "cli-orphan-", "--force",
	})
	require.NoError(t, err)
	assert.Contains(t, forceOut.String(), "[EXECUTED] Matched: 1, Deleted: 1")
}

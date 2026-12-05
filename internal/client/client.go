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

package client

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/fake"
	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sh0jitmy/sakura_elb_test/internal/version"
)

// Options configures the Sakura Cloud API client built via sacloud-sdk-go.
// Unset fields defer to saclient's native environment variables (SAKURA_*, SAKURACLOUD_*, USACLOUD_*)
// and usacloud profile resolution.
type Options struct {
	Profile        string
	TraceMode      string
	APIRootURL     string
	RequestTimeout time.Duration
	UseFake        bool
	Environ        []string
}

type endpointRewritingCaller struct {
	base        iaas.APICaller
	defaultRoot string
	defaultZone string
	targetRoot  string
	targetZone  string
}

func (c *endpointRewritingCaller) Do(ctx context.Context, method, uri string, body any) ([]byte, error) {
	rewritten := rewriteIaaSURL(uri, c.defaultRoot, c.defaultZone, c.targetRoot, c.targetZone)
	return c.base.Do(ctx, method, rewritten, body)
}

func rewriteIaaSURL(uri, defaultRoot, defaultZone, targetRoot, targetZone string) string {
	baseRoot := strings.TrimRight(defaultRoot, "/")
	rest, ok := strings.CutPrefix(uri, baseRoot)
	if !ok {
		return uri
	}

	effectiveRoot := baseRoot
	if trimmed := strings.TrimRight(strings.TrimSpace(targetRoot), "/"); trimmed != "" {
		effectiveRoot = trimmed
	}

	if tz := strings.TrimSpace(targetZone); tz != "" && defaultZone != "" {
		zonePrefix := "/" + defaultZone + "/"
		if afterZone, matched := strings.CutPrefix(rest, zonePrefix); matched {
			rest = "/" + tz + "/" + afterZone
		}
	}

	return effectiveRoot + rest
}

// NewProxyLBAPI constructs an iaas.ProxyLBAPI backed by sacloud-sdk-go.
// When opts.UseFake is true, it returns the in-memory fake driver from api/iaas/fake.
// Otherwise, it initializes common/saclient from environment variables and usacloud profiles,
// and applies resolved IaaS endpoint / default-zone settings (SAKURA_ENDPOINTS_IAAS,
// SAKURA_API_ROOT_URL, SAKURACLOUD_API_ROOT_URL, SAKURA_DEFAULT_ZONE) in a concurrency-safe manner.
func NewProxyLBAPI(opts Options) (iaas.ProxyLBAPI, error) {
	if opts.UseFake {
		return fake.NewProxyLBOp(), nil
	}

	var sa saclient.Client
	env := opts.Environ
	if env == nil {
		env = os.Environ()
	}
	if opts.Profile != "" {
		env = append(append([]string(nil), env...), "SAKURA_PROFILE="+opts.Profile)
	}

	if err := sa.SetEnviron(env); err != nil {
		return nil, fmt.Errorf("failed to load Sakura Cloud environment settings: %w", err)
	}

	if opts.APIRootURL != "" {
		if err := sa.SetWith(saclient.WithRootURL(opts.APIRootURL)); err != nil {
			return nil, fmt.Errorf("failed to set API root URL: %w", err)
		}
	}
	if opts.TraceMode != "" {
		if err := sa.SetWith(saclient.WithTraceMode(opts.TraceMode)); err != nil {
			return nil, fmt.Errorf("failed to set trace mode: %w", err)
		}
	}
	if opts.RequestTimeout > 0 {
		if err := sa.SetWith(saclient.WithDefaultTimeout(opts.RequestTimeout)); err != nil {
			return nil, fmt.Errorf("failed to set request timeout: %w", err)
		}
	}
	ua := fmt.Sprintf("sakura-elb-test/%s", version.Version)
	if err := sa.SetWith(saclient.WithUserAgent(ua)); err != nil {
		return nil, fmt.Errorf("failed to set user agent: %w", err)
	}

	if err := sa.Populate(); err != nil {
		return nil, fmt.Errorf("failed to populate Sakura Cloud client (check SAKURA_PROFILE, SAKURA_ACCESS_TOKEN/SAKURA_ACCESS_TOKEN_SECRET, or Service Principal env vars): %w", err)
	}

	epCfg, err := sa.EndpointConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve Sakura Cloud endpoint configuration: %w", err)
	}

	targetRoot := resolveIaaSRootURL(opts.APIRootURL, epCfg)
	targetZone := ""
	if epCfg != nil {
		//nolint:staticcheck // DefaultZone is intentionally read for api/iaas global resource (ProxyLB) compatibility.
		targetZone = strings.TrimSpace(epCfg.DefaultZone)
	}

	var caller iaas.APICaller = iaas.NewClientFromSaclient(&sa)
	if targetRoot != "" || targetZone != "" {
		caller = &endpointRewritingCaller{
			base:        caller,
			defaultRoot: iaas.SakuraCloudAPIRoot,
			defaultZone: iaas.APIDefaultZone,
			targetRoot:  targetRoot,
			targetZone:  targetZone,
		}
	}
	return iaas.NewProxyLBOp(caller), nil
}

func resolveIaaSRootURL(explicitRoot string, epCfg *saclient.EndpointConfig) string {
	if trimmed := strings.TrimSpace(explicitRoot); trimmed != "" {
		return trimmed
	}
	if epCfg == nil {
		return ""
	}
	if iaasEP := strings.TrimSpace(epCfg.Endpoints["iaas"]); iaasEP != "" {
		return iaasEP
	}
	//nolint:staticcheck // APIRootURL is intentionally read as fallback for SAKURA_API_ROOT_URL / SAKURACLOUD_API_ROOT_URL compatibility with api/iaas.
	return strings.TrimSpace(epCfg.APIRootURL)
}

// HasAuthEnv reports whether any standard Sakura Cloud authentication environment variables are set,
// matching saclient's supported SAKURA_*, SAKURACLOUD_*, and USACLOUD_* authentication variables.
func HasAuthEnv(lookup func(string) (string, bool)) bool {
	if lookup == nil {
		lookup = os.LookupEnv
	}
	if hasNonEmpty(lookup, "SAKURA_PROFILE") ||
		hasNonEmpty(lookup, "SAKURACLOUD_PROFILE") ||
		hasNonEmpty(lookup, "USACLOUD_PROFILE") {
		return true
	}
	if hasNonEmpty(lookup, "SAKURA_ACCESS_TOKEN") && hasNonEmpty(lookup, "SAKURA_ACCESS_TOKEN_SECRET") {
		return true
	}
	if hasNonEmpty(lookup, "SAKURACLOUD_ACCESS_TOKEN") && hasNonEmpty(lookup, "SAKURACLOUD_ACCESS_TOKEN_SECRET") {
		return true
	}
	if hasNonEmpty(lookup, "SAKURA_SERVICE_PRINCIPAL_ID") &&
		(hasNonEmpty(lookup, "SAKURA_PRIVATE_KEY") || hasNonEmpty(lookup, "SAKURA_PRIVATE_KEY_PATH")) {
		return true
	}
	if hasNonEmpty(lookup, "SAKURACLOUD_SERVICE_PRINCIPAL_ID") &&
		(hasNonEmpty(lookup, "SAKURACLOUD_PRIVATE_KEY") || hasNonEmpty(lookup, "SAKURACLOUD_PRIVATE_KEY_PATH")) {
		return true
	}
	return false
}

func hasNonEmpty(lookup func(string) (string, bool), key string) bool {
	v, ok := lookup(key)
	return ok && strings.TrimSpace(v) != ""
}

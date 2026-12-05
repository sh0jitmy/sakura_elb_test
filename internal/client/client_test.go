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
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestNewProxyLBAPI_FakeDriver(t *testing.T) {
	t.Parallel()

	api, err := NewProxyLBAPI(Options{UseFake: true})
	require.NoError(t, err)
	require.NotNil(t, api)

	ctx := context.Background()
	created, err := api.Create(ctx, &iaas.ProxyLBCreateRequest{
		Name: "client-fake-test",
	})
	require.NoError(t, err)
	require.False(t, created.ID.IsEmpty())

	require.NoError(t, api.Delete(ctx, created.ID))
}

func TestNewProxyLBAPI_EnvEndpointAndTokenInheritance(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		buildOptions   func(serverURL string) Options
		wantPathPrefix string
		wantUser       string
		wantPass       string
	}{
		{
			name: "SAKURA_API_ROOT_URL and SAKURA_ACCESS_TOKEN",
			buildOptions: func(serverURL string) Options {
				return Options{
					Environ: []string{
						"SAKURA_API_ROOT_URL=" + serverURL + "/cloud/zone",
						"SAKURA_ACCESS_TOKEN=tok-sakura",
						"SAKURA_ACCESS_TOKEN_SECRET=sec-sakura",
						"SAKURA_API_REQUEST_TIMEOUT=15",
					},
				}
			},
			wantPathPrefix: "/cloud/zone/is1a/api/cloud/1.1/commonserviceitem",
			wantUser:       "tok-sakura",
			wantPass:       "sec-sakura",
		},
		{
			name: "legacy SAKURACLOUD_API_ROOT_URL and SAKURACLOUD_ACCESS_TOKEN",
			buildOptions: func(serverURL string) Options {
				return Options{
					Environ: []string{
						"SAKURACLOUD_API_ROOT_URL=" + serverURL + "/legacy/zone/",
						"SAKURACLOUD_ACCESS_TOKEN=tok-legacy",
						"SAKURACLOUD_ACCESS_TOKEN_SECRET=sec-legacy",
					},
				}
			},
			wantPathPrefix: "/legacy/zone/is1a/api/cloud/1.1/commonserviceitem",
			wantUser:       "tok-legacy",
			wantPass:       "sec-legacy",
		},
		{
			name: "SAKURA_ENDPOINTS_IAAS and SAKURA_DEFAULT_ZONE",
			buildOptions: func(serverURL string) Options {
				return Options{
					Environ: []string{
						"SAKURA_ENDPOINTS_IAAS=" + serverURL + "/custom/zone",
						"SAKURA_DEFAULT_ZONE=tk1a",
						"SAKURA_ACCESS_TOKEN=tok-ep",
						"SAKURA_ACCESS_TOKEN_SECRET=sec-ep",
					},
				}
			},
			wantPathPrefix: "/custom/zone/tk1a/api/cloud/1.1/commonserviceitem",
			wantUser:       "tok-ep",
			wantPass:       "sec-ep",
		},
		{
			name: "explicit APIRootURL overrides SAKURA_ENDPOINTS_IAAS",
			buildOptions: func(serverURL string) Options {
				return Options{
					APIRootURL:     serverURL + "/override/zone",
					RequestTimeout: 10 * time.Second,
					Environ: []string{
						"SAKURA_ENDPOINTS_IAAS=https://invalid.example.invalid/cloud/zone",
						"SAKURA_ACCESS_TOKEN=tok-override",
						"SAKURA_ACCESS_TOKEN_SECRET=sec-override",
					},
				}
			},
			wantPathPrefix: "/override/zone/is1a/api/cloud/1.1/commonserviceitem",
			wantUser:       "tok-override",
			wantPass:       "sec-override",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var gotPath, gotUser, gotPass string
			var hasBasicAuth bool

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotUser, gotPass, hasBasicAuth = r.BasicAuth()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"Total":0,"From":0,"Count":0,"CommonServiceItems":[]}`))
			}))
			defer srv.Close()

			api, err := NewProxyLBAPI(tc.buildOptions(srv.URL))
			require.NoError(t, err)
			require.NotNil(t, api)

			res, err := api.Find(context.Background(), &iaas.FindCondition{})
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, 0, res.Total)
			assert.Equal(t, tc.wantPathPrefix, gotPath)
			assert.True(t, hasBasicAuth)
			assert.Equal(t, tc.wantUser, gotUser)
			assert.Equal(t, tc.wantPass, gotPass)
		})
	}
}

func TestRewriteIaaSURL(t *testing.T) {
	t.Parallel()

	base := "https://secure.sakura.ad.jp/cloud/zone"
	uri := base + "/is1a/api/cloud/1.1/commonserviceitem"

	assert.Equal(t,
		"http://localhost:8080/cloud/zone/is1a/api/cloud/1.1/commonserviceitem",
		rewriteIaaSURL(uri, base, "is1a", "http://localhost:8080/cloud/zone/", ""),
	)
	assert.Equal(t,
		"https://secure.sakura.ad.jp/cloud/zone/tk1a/api/cloud/1.1/commonserviceitem",
		rewriteIaaSURL(uri, base, "is1a", "", "tk1a"),
	)
	assert.Equal(t,
		"https://other.example.com/custom/path",
		rewriteIaaSURL("https://other.example.com/custom/path", base, "is1a", "http://localhost:8080", "tk1a"),
	)
}

func TestHasAuthEnv(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{name: "empty", env: map[string]string{}, want: false},
		{name: "sakura profile", env: map[string]string{"SAKURA_PROFILE": "prod"}, want: true},
		{name: "legacy profile", env: map[string]string{"SAKURACLOUD_PROFILE": "default"}, want: true},
		{name: "usacloud profile", env: map[string]string{"USACLOUD_PROFILE": "dev"}, want: true},
		{name: "access token pair", env: map[string]string{"SAKURA_ACCESS_TOKEN": "t", "SAKURA_ACCESS_TOKEN_SECRET": "s"}, want: true},
		{name: "legacy access token pair", env: map[string]string{"SAKURACLOUD_ACCESS_TOKEN": "t", "SAKURACLOUD_ACCESS_TOKEN_SECRET": "s"}, want: true},
		{name: "token without secret", env: map[string]string{"SAKURA_ACCESS_TOKEN": "t"}, want: false},
		{name: "service principal key path", env: map[string]string{"SAKURA_SERVICE_PRINCIPAL_ID": "sp", "SAKURA_PRIVATE_KEY_PATH": "/tmp/k.pem"}, want: true},
		{name: "service principal inline key", env: map[string]string{"SAKURA_SERVICE_PRINCIPAL_ID": "sp", "SAKURA_PRIVATE_KEY": "pem"}, want: true},
		{name: "legacy service principal", env: map[string]string{"SAKURACLOUD_SERVICE_PRINCIPAL_ID": "sp", "SAKURACLOUD_PRIVATE_KEY_PATH": "/tmp/k.pem"}, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := HasAuthEnv(func(k string) (string, bool) {
				v, ok := tc.env[k]
				return v, ok
			})
			assert.Equal(t, tc.want, got)
		})
	}
}

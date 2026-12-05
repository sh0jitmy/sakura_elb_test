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

// Package main provides the CLI entrypoint for running Sakura Cloud Enhanced Load Balancer (ProxyLB) API tests.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/sacloud/sacloud-sdk-go/api/iaas"
	"github.com/sacloud/sacloud-sdk-go/api/iaas/types"
	"github.com/sh0jitmy/sakura_elb_test/internal/client"
	"github.com/sh0jitmy/sakura_elb_test/internal/domain"
	"github.com/sh0jitmy/sakura_elb_test/internal/service"
	"github.com/sh0jitmy/sakura_elb_test/internal/version"
	"github.com/urfave/cli/v2"
)

type apiFactory func(opts client.Options) (iaas.ProxyLBAPI, error)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app := newCLIApp(os.Stdout, os.Stderr, client.NewProxyLBAPI)
	if err := app.RunContext(ctx, os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func newCLIApp(stdout, stderr io.Writer, factory apiFactory) *cli.App {
	globalFlags := []cli.Flag{
		&cli.StringFlag{
			Name:  "profile",
			Usage: "usacloud profile name override (defaults to SAKURA_PROFILE / SAKURACLOUD_PROFILE / USACLOUD_PROFILE)",
		},
		&cli.StringFlag{
			Name:  "api-root-url",
			Usage: "Sakura Cloud IaaS API root URL override (defaults to SAKURA_ENDPOINTS_IAAS / SAKURA_API_ROOT_URL / SAKURACLOUD_API_ROOT_URL)",
		},
		&cli.StringFlag{
			Name:  "trace",
			Usage: "sacloud-sdk-go trace mode override: api, http, all (defaults to SAKURA_TRACE)",
		},
		&cli.DurationFlag{
			Name:  "request-timeout",
			Usage: "Per-request HTTP timeout override (defaults to SAKURA_API_REQUEST_TIMEOUT or SDK default)",
		},
		&cli.BoolFlag{
			Name:    "fake",
			Usage:   "Use sacloud-sdk-go in-memory fake driver instead of the real Sakura Cloud API",
			EnvVars: []string{"ELB_TEST_USE_FAKE"},
		},
		&cli.BoolFlag{
			Name:  "json",
			Usage: "Output structured JSON result to stdout",
		},
		&cli.BoolFlag{
			Name:  "debug",
			Usage: "Enable debug-level structured logs to stderr",
		},
	}

	return &cli.App{
		Name:      "sakura-elb-test",
		Usage:     "Sakura Cloud Enhanced Load Balancer (ProxyLB) API test runner built with sacloud-sdk-go",
		Version:   fmt.Sprintf("%s (commit=%s date=%s)", version.Version, version.Commit, version.Date),
		Writer:    stdout,
		ErrWriter: stderr,
		Flags:     globalFlags,
		Commands: []*cli.Command{
			newRunCommand(stdout, stderr, factory),
			newListCommand(stdout, stderr, factory),
			newInspectCommand(stdout, stderr, factory),
			newCleanupCommand(stdout, stderr, factory),
		},
	}
}

func buildLogger(stderr io.Writer, debug bool) *slog.Logger {
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}
	return slog.New(service.NewSecureJSONHandler(stderr, level))
}

func buildClientOptions(c *cli.Context) client.Options {
	return client.Options{
		Profile:        c.String("profile"),
		APIRootURL:     c.String("api-root-url"),
		TraceMode:      c.String("trace"),
		RequestTimeout: c.Duration("request-timeout"),
		UseFake:        c.Bool("fake"),
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func newRunCommand(stdout, stderr io.Writer, factory apiFactory) *cli.Command {
	defaults := domain.DefaultTestConfig()
	return &cli.Command{
		Name:  "run",
		Usage: "Run Enhanced Load Balancer (ProxyLB) API test suites against Sakura Cloud",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "suite",
				Aliases: []string{"s"},
				Value:   string(domain.SuiteAll),
				Usage:   "Test suite to execute: all, crud, settings, cert, monitor",
			},
			&cli.StringFlag{
				Name:    "region",
				Value:   defaults.Region,
				Usage:   "ELB region: is1, tk1, anycast",
				EnvVars: []string{"ELB_TEST_REGION"},
			},
			&cli.IntFlag{
				Name:    "plan",
				Value:   defaults.Plan,
				Usage:   "Initial CPS plan (100, 500, 1000, 5000, 10000, 50000, 100000, 400000)",
				EnvVars: []string{"ELB_TEST_PLAN"},
			},
			&cli.IntFlag{
				Name:    "upgrade-plan",
				Value:   defaults.UpgradePlan,
				Usage:   "Target CPS plan for ChangePlan API verification",
				EnvVars: []string{"ELB_TEST_UPGRADE_PLAN"},
			},
			&cli.BoolFlag{
				Name:    "skip-plan-change",
				Usage:   "Skip ChangePlan API test step",
				EnvVars: []string{"ELB_TEST_SKIP_PLAN_CHANGE"},
			},
			&cli.BoolFlag{
				Name:    "use-vip-failover",
				Usage:   "Enable VIP failover on created test ELBs",
				EnvVars: []string{"ELB_TEST_USE_VIP_FAILOVER"},
			},
			&cli.StringFlag{
				Name:    "prefix",
				Value:   defaults.NamePrefix,
				Usage:   "Name prefix for test ELB resources",
				EnvVars: []string{"ELB_TEST_NAME_PREFIX"},
			},
			&cli.StringFlag{
				Name:    "tag",
				Value:   defaults.Tag,
				Usage:   "Tag attached to test ELB resources for identification and cleanup",
				EnvVars: []string{"ELB_TEST_TAG"},
			},
			&cli.StringFlag{
				Name:    "server0",
				Usage:   "Sorry server IPv4 address (optional)",
				EnvVars: []string{"ELB_TEST_SERVER0", "SAKURACLOUD_PROXYLB_SERVER0"},
			},
			&cli.StringFlag{
				Name:    "server1",
				Usage:   "Primary backend server IPv4 address (optional)",
				EnvVars: []string{"ELB_TEST_SERVER1", "SAKURACLOUD_PROXYLB_SERVER1"},
			},
			&cli.StringFlag{
				Name:    "server2",
				Usage:   "Secondary backend server IPv4 address (optional)",
				EnvVars: []string{"ELB_TEST_SERVER2", "SAKURACLOUD_PROXYLB_SERVER2"},
			},
			&cli.StringFlag{
				Name:    "syslog-server",
				Usage:   "Syslog destination IPv4 address (optional)",
				EnvVars: []string{"ELB_TEST_SYSLOG_SERVER"},
			},
			&cli.IntFlag{
				Name:    "syslog-port",
				Value:   defaults.SyslogPort,
				Usage:   "Syslog destination UDP port",
				EnvVars: []string{"ELB_TEST_SYSLOG_PORT"},
			},
			&cli.StringFlag{
				Name:    "cert-cn",
				Value:   defaults.CertCommonName,
				Usage:   "Common Name for ephemeral self-signed TLS certificate test",
				EnvVars: []string{"ELB_TEST_CERT_CN"},
			},
			&cli.BoolFlag{
				Name:    "letsencrypt",
				Usage:   "Enable Let's Encrypt RenewLetsEncryptCert test (requires DNS CNAME setup)",
				EnvVars: []string{"ELB_TEST_ENABLE_LETSENCRYPT"},
			},
			&cli.StringFlag{
				Name:    "letsencrypt-cn",
				Usage:   "Common Name for Let's Encrypt test",
				EnvVars: []string{"ELB_TEST_LETSENCRYPT_CN", "SAKURACLOUD_PROXYLB_COMMON_NAME"},
			},
			&cli.StringFlag{
				Name:    "letsencrypt-alt",
				Usage:   "Subject Alternative Name for Let's Encrypt test",
				EnvVars: []string{"ELB_TEST_LETSENCRYPT_ALT", "SAKURACLOUD_PROXYLB_ALT_NAME"},
			},
			&cli.DurationFlag{
				Name:    "timeout",
				Value:   defaults.Timeout,
				Usage:   "Overall timeout for the entire test run",
				EnvVars: []string{"ELB_TEST_TIMEOUT"},
			},
			&cli.BoolFlag{
				Name:    "keep-on-failure",
				Usage:   "Keep created ELB resources when a test fails for manual inspection",
				EnvVars: []string{"ELB_TEST_KEEP_ON_FAILURE"},
			},
		},
		Action: func(c *cli.Context) error {
			suite, err := domain.ParseSuiteName(c.String("suite"))
			if err != nil {
				return err
			}

			cfg := domain.TestConfig{
				NamePrefix:            c.String("prefix"),
				Tag:                   c.String("tag"),
				Region:                c.String("region"),
				Plan:                  c.Int("plan"),
				UpgradePlan:           c.Int("upgrade-plan"),
				SkipPlanChange:        c.Bool("skip-plan-change"),
				UseVIPFailover:        c.Bool("use-vip-failover"),
				SorryServerIP:         c.String("server0"),
				Server1IP:             c.String("server1"),
				Server2IP:             c.String("server2"),
				SyslogServerIP:        c.String("syslog-server"),
				SyslogPort:            c.Int("syslog-port"),
				CertCommonName:        c.String("cert-cn"),
				CertPEM:               os.Getenv("ELB_TEST_CERT_PEM"),
				KeyPEM:                os.Getenv("ELB_TEST_KEY_PEM"),
				IntermediatePEM:       os.Getenv("ELB_TEST_INTERMEDIATE_PEM"),
				EnableLetsEncrypt:     c.Bool("letsencrypt"),
				LetsEncryptCommonName: c.String("letsencrypt-cn"),
				LetsEncryptAltName:    c.String("letsencrypt-alt"),
				Timeout:               c.Duration("timeout"),
				KeepOnFailure:         c.Bool("keep-on-failure"),
			}

			api, err := factory(buildClientOptions(c))
			if err != nil {
				return err
			}

			logger := buildLogger(stderr, c.Bool("debug"))
			runner, err := service.NewRunner(api, cfg, logger)
			if err != nil {
				return err
			}

			report, err := runner.Run(c.Context, suite)
			if err != nil {
				return err
			}

			if c.Bool("json") {
				if err := writeJSON(stdout, report); err != nil {
					return err
				}
			} else {
				if _, err := fmt.Fprint(stdout, report.FormatSummary()); err != nil {
					return err
				}
			}

			if report.HasFailures() {
				return fmt.Errorf("%d test step(s) failed", report.Failed)
			}
			return nil
		},
	}
}

func newListCommand(stdout, stderr io.Writer, factory apiFactory) *cli.Command {
	return &cli.Command{
		Name:  "list",
		Usage: "List Enhanced Load Balancer (ProxyLB) resources in the account",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "tag",
				Usage: "Filter ELBs containing this tag",
			},
			&cli.StringFlag{
				Name:  "prefix",
				Usage: "Filter ELBs whose name starts with this prefix",
			},
		},
		Action: func(c *cli.Context) error {
			api, err := factory(buildClientOptions(c))
			if err != nil {
				return err
			}
			mgr, err := service.NewManager(api, buildLogger(stderr, c.Bool("debug")))
			if err != nil {
				return err
			}
			items, err := mgr.List(c.Context, c.String("tag"), c.String("prefix"))
			if err != nil {
				return err
			}
			if c.Bool("json") {
				return writeJSON(stdout, items)
			}
			if len(items) == 0 {
				_, err = fmt.Fprintln(stdout, "No Enhanced Load Balancer resources found.")
				return err
			}
			for _, item := range items {
				if _, err = fmt.Fprintf(stdout, "%s\t%s\tplan=%d\tregion=%s\tfqdn=%s\ttags=%v\n",
					item.ID, item.Name, item.Plan, item.Region, item.FQDN, item.Tags); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newInspectCommand(stdout, stderr io.Writer, factory apiFactory) *cli.Command {
	return &cli.Command{
		Name:  "inspect",
		Usage: "Inspect configuration, health status, certificate metadata, and connection metrics of an ELB",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:     "id",
				Required: true,
				Usage:    "Target Enhanced Load Balancer resource ID",
			},
		},
		Action: func(c *cli.Context) error {
			api, err := factory(buildClientOptions(c))
			if err != nil {
				return err
			}
			mgr, err := service.NewManager(api, buildLogger(stderr, c.Bool("debug")))
			if err != nil {
				return err
			}
			id := types.StringID(c.String("id"))
			if id.IsEmpty() {
				return errors.New("valid numeric ELB --id is required")
			}
			res, err := mgr.Inspect(c.Context, id)
			if err != nil {
				return err
			}
			return writeJSON(stdout, res)
		},
	}
}

func newCleanupCommand(stdout, stderr io.Writer, factory apiFactory) *cli.Command {
	defaults := domain.DefaultTestConfig()
	return &cli.Command{
		Name:  "cleanup",
		Usage: "Find and delete leftover test ELB resources safely (dry-run by default)",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "tag",
				Value:   defaults.Tag,
				Usage:   "Target tag for cleanup",
				EnvVars: []string{"ELB_TEST_TAG"},
			},
			&cli.StringFlag{
				Name:    "prefix",
				Value:   defaults.NamePrefix,
				Usage:   "Target name prefix for cleanup",
				EnvVars: []string{"ELB_TEST_NAME_PREFIX"},
			},
			&cli.BoolFlag{
				Name:  "force",
				Usage: "Actually delete matching ELB resources (without --force, runs in dry-run mode)",
			},
		},
		Action: func(c *cli.Context) error {
			api, err := factory(buildClientOptions(c))
			if err != nil {
				return err
			}
			mgr, err := service.NewManager(api, buildLogger(stderr, c.Bool("debug")))
			if err != nil {
				return err
			}
			res, err := mgr.Cleanup(c.Context, c.String("tag"), c.String("prefix"), !c.Bool("force"))
			if err != nil {
				return err
			}
			if c.Bool("json") {
				return writeJSON(stdout, res)
			}
			mode := "DRY-RUN"
			if !res.DryRun {
				mode = "EXECUTED"
			}
			if _, err = fmt.Fprintf(stdout, "[%s] Matched: %d, Deleted: %d, Errors: %d\n",
				mode, len(res.Matched), len(res.Deleted), len(res.Errors)); err != nil {
				return err
			}
			for _, item := range res.Matched {
				if _, err = fmt.Fprintf(stdout, "  - %s (%s) region=%s plan=%d\n",
					item.ID, item.Name, item.Region, item.Plan); err != nil {
					return err
				}
			}
			if len(res.Errors) > 0 {
				return fmt.Errorf("cleanup encountered %d error(s): %v", len(res.Errors), res.Errors)
			}
			return nil
		},
	}
}

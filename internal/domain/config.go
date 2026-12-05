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
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SuiteName identifies which Enhanced Load Balancer API test suite to execute.
type SuiteName string

const (
	SuiteAll      SuiteName = "all"
	SuiteCRUD     SuiteName = "crud"
	SuiteSettings SuiteName = "settings"
	SuiteCert     SuiteName = "cert"
	SuiteMonitor  SuiteName = "monitor"
)

var validRegions = []string{"is1", "tk1", "anycast"}

var validPlans = []int{100, 500, 1000, 5000, 10000, 50000, 100000, 400000}

// ParseSuiteName parses and validates a suite name string.
func ParseSuiteName(raw string) (SuiteName, error) {
	switch SuiteName(strings.ToLower(strings.TrimSpace(raw))) {
	case "", SuiteAll:
		return SuiteAll, nil
	case SuiteCRUD:
		return SuiteCRUD, nil
	case SuiteSettings:
		return SuiteSettings, nil
	case SuiteCert:
		return SuiteCert, nil
	case SuiteMonitor:
		return SuiteMonitor, nil
	default:
		return "", fmt.Errorf("unsupported suite %q (allowed: all, crud, settings, cert, monitor)", raw)
	}
}

// TestConfig defines parameters for executing Enhanced Load Balancer (ProxyLB) API tests.
type TestConfig struct {
	NamePrefix            string
	Tag                   string
	Region                string
	Plan                  int
	UpgradePlan           int
	SkipPlanChange        bool
	UseVIPFailover        bool
	SorryServerIP         string
	Server1IP             string
	Server2IP             string
	SyslogServerIP        string
	SyslogPort            int
	CertCommonName        string
	CertPEM               string
	KeyPEM                string
	IntermediatePEM       string
	EnableLetsEncrypt     bool
	LetsEncryptCommonName string
	LetsEncryptAltName    string
	Timeout               time.Duration
	KeepOnFailure         bool
}

// DefaultTestConfig returns a TestConfig populated with safe defaults.
func DefaultTestConfig() TestConfig {
	return TestConfig{
		NamePrefix:     "sakura-elb-test",
		Tag:            "sakura-elb-test",
		Region:         "is1",
		Plan:           100,
		UpgradePlan:    500,
		SkipPlanChange: false,
		UseVIPFailover: false,
		SyslogPort:     514,
		CertCommonName: "elb-test.example.com",
		Timeout:        10 * time.Minute,
		KeepOnFailure:  false,
	}
}

// TestConfigFromEnv loads TestConfig by layering environment variables onto DefaultTestConfig.
func TestConfigFromEnv() (TestConfig, error) {
	return TestConfigFromLookup(os.LookupEnv)
}

// TestConfigFromLookup loads TestConfig using the supplied environment lookup function.
func TestConfigFromLookup(lookup func(string) (string, bool)) (TestConfig, error) {
	cfg := DefaultTestConfig()

	if v := firstNonEmpty(lookup, "ELB_TEST_NAME_PREFIX"); v != "" {
		cfg.NamePrefix = v
	}
	if v := firstNonEmpty(lookup, "ELB_TEST_TAG"); v != "" {
		cfg.Tag = v
	}
	if v := firstNonEmpty(lookup, "ELB_TEST_REGION"); v != "" {
		cfg.Region = strings.ToLower(strings.TrimSpace(v))
	}
	if v := firstNonEmpty(lookup, "ELB_TEST_PLAN"); v != "" {
		plan, err := strconv.Atoi(v)
		if err != nil {
			return TestConfig{}, fmt.Errorf("invalid ELB_TEST_PLAN %q: %w", v, err)
		}
		cfg.Plan = plan
	}
	if v := firstNonEmpty(lookup, "ELB_TEST_UPGRADE_PLAN"); v != "" {
		plan, err := strconv.Atoi(v)
		if err != nil {
			return TestConfig{}, fmt.Errorf("invalid ELB_TEST_UPGRADE_PLAN %q: %w", v, err)
		}
		cfg.UpgradePlan = plan
	}
	if v := firstNonEmpty(lookup, "ELB_TEST_SKIP_PLAN_CHANGE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return TestConfig{}, fmt.Errorf("invalid ELB_TEST_SKIP_PLAN_CHANGE %q: %w", v, err)
		}
		cfg.SkipPlanChange = b
	}
	if v := firstNonEmpty(lookup, "ELB_TEST_USE_VIP_FAILOVER"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return TestConfig{}, fmt.Errorf("invalid ELB_TEST_USE_VIP_FAILOVER %q: %w", v, err)
		}
		cfg.UseVIPFailover = b
	}

	cfg.SorryServerIP = firstNonEmpty(lookup, "ELB_TEST_SERVER0", "SAKURACLOUD_PROXYLB_SERVER0")
	cfg.Server1IP = firstNonEmpty(lookup, "ELB_TEST_SERVER1", "SAKURACLOUD_PROXYLB_SERVER1")
	cfg.Server2IP = firstNonEmpty(lookup, "ELB_TEST_SERVER2", "SAKURACLOUD_PROXYLB_SERVER2")
	cfg.SyslogServerIP = firstNonEmpty(lookup, "ELB_TEST_SYSLOG_SERVER")

	if v := firstNonEmpty(lookup, "ELB_TEST_SYSLOG_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil {
			return TestConfig{}, fmt.Errorf("invalid ELB_TEST_SYSLOG_PORT %q: %w", v, err)
		}
		cfg.SyslogPort = port
	}

	if v := firstNonEmpty(lookup, "ELB_TEST_CERT_CN"); v != "" {
		cfg.CertCommonName = v
	}
	cfg.CertPEM = firstNonEmpty(lookup, "ELB_TEST_CERT_PEM")
	cfg.KeyPEM = firstNonEmpty(lookup, "ELB_TEST_KEY_PEM")
	cfg.IntermediatePEM = firstNonEmpty(lookup, "ELB_TEST_INTERMEDIATE_PEM")

	if v := firstNonEmpty(lookup, "ELB_TEST_ENABLE_LETSENCRYPT"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return TestConfig{}, fmt.Errorf("invalid ELB_TEST_ENABLE_LETSENCRYPT %q: %w", v, err)
		}
		cfg.EnableLetsEncrypt = b
	}
	cfg.LetsEncryptCommonName = firstNonEmpty(lookup, "ELB_TEST_LETSENCRYPT_CN", "SAKURACLOUD_PROXYLB_COMMON_NAME")
	cfg.LetsEncryptAltName = firstNonEmpty(lookup, "ELB_TEST_LETSENCRYPT_ALT", "SAKURACLOUD_PROXYLB_ALT_NAME")

	if v := firstNonEmpty(lookup, "ELB_TEST_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return TestConfig{}, fmt.Errorf("invalid ELB_TEST_TIMEOUT %q: %w", v, err)
		}
		cfg.Timeout = d
	}
	if v := firstNonEmpty(lookup, "ELB_TEST_KEEP_ON_FAILURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return TestConfig{}, fmt.Errorf("invalid ELB_TEST_KEEP_ON_FAILURE %q: %w", v, err)
		}
		cfg.KeepOnFailure = b
	}

	return cfg, nil
}

// Validate verifies that all configuration fields are well-formed.
func (c TestConfig) Validate() error {
	var errs []error

	if strings.TrimSpace(c.NamePrefix) == "" {
		errs = append(errs, errors.New("name prefix must not be empty"))
	}
	if strings.TrimSpace(c.Tag) == "" {
		errs = append(errs, errors.New("tag must not be empty"))
	}
	if !slices.Contains(validRegions, c.Region) {
		errs = append(errs, fmt.Errorf("invalid region %q (allowed: %s)", c.Region, strings.Join(validRegions, ", ")))
	}
	if !slices.Contains(validPlans, c.Plan) {
		errs = append(errs, fmt.Errorf("invalid plan %d (allowed: %v)", c.Plan, validPlans))
	}
	if !c.SkipPlanChange && !slices.Contains(validPlans, c.UpgradePlan) {
		errs = append(errs, fmt.Errorf("invalid upgrade plan %d (allowed: %v)", c.UpgradePlan, validPlans))
	}
	if c.Timeout <= 0 {
		errs = append(errs, fmt.Errorf("timeout must be positive, got %s", c.Timeout))
	}
	if c.SyslogPort < 0 || c.SyslogPort > 65535 {
		errs = append(errs, fmt.Errorf("syslog port must be between 0 and 65535, got %d", c.SyslogPort))
	}

	for field, ip := range map[string]string{
		"sorry_server_ip":  c.SorryServerIP,
		"server1_ip":       c.Server1IP,
		"server2_ip":       c.Server2IP,
		"syslog_server_ip": c.SyslogServerIP,
	} {
		if ip == "" {
			continue
		}
		addr, err := netip.ParseAddr(ip)
		if err != nil || !addr.Is4() {
			errs = append(errs, fmt.Errorf("%s must be a valid IPv4 address, got %q", field, ip))
		}
	}

	if (c.CertPEM != "") != (c.KeyPEM != "") {
		errs = append(errs, errors.New("both cert_pem and key_pem must be specified together"))
	}
	if c.EnableLetsEncrypt && strings.TrimSpace(c.LetsEncryptCommonName) == "" {
		errs = append(errs, errors.New("lets_encrypt_common_name is required when enable_lets_encrypt is true"))
	}

	return errors.Join(errs...)
}

// HasBackendServers reports whether at least one backend server IP is configured.
func (c TestConfig) HasBackendServers() bool {
	return c.Server1IP != "" || c.Server2IP != ""
}

func firstNonEmpty(lookup func(string) (string, bool), keys ...string) string {
	for _, k := range keys {
		if v, ok := lookup(k); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

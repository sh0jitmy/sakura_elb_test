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
	"fmt"
	"strings"
	"time"
)

// StepStatus represents the outcome of an individual API test step.
type StepStatus string

const (
	StatusPassed  StepStatus = "passed"
	StatusFailed  StepStatus = "failed"
	StatusSkipped StepStatus = "skipped"
)

// StepResult captures the outcome and timing of a single API verification step.
type StepResult struct {
	Suite      SuiteName  `json:"suite"`
	Name       string     `json:"name"`
	Status     StepStatus `json:"status"`
	DurationMs int64      `json:"duration_ms"`
	Detail     string     `json:"detail,omitempty"`
	Error      string     `json:"error,omitempty"`
}

// SuiteReport aggregates all test step results from a test run.
type SuiteReport struct {
	StartedAt          time.Time    `json:"started_at"`
	FinishedAt         time.Time    `json:"finished_at"`
	DurationMs         int64        `json:"duration_ms"`
	Suite              SuiteName    `json:"suite"`
	Region             string       `json:"region"`
	CreatedResourceIDs []string     `json:"created_resource_ids,omitempty"`
	Steps              []StepResult `json:"steps"`
	Passed             int          `json:"passed"`
	Failed             int          `json:"failed"`
	Skipped            int          `json:"skipped"`
}

// NewSuiteReport creates a new initialized SuiteReport.
func NewSuiteReport(suite SuiteName, region string, startedAt time.Time) *SuiteReport {
	return &SuiteReport{
		StartedAt: startedAt.UTC(),
		Suite:     suite,
		Region:    region,
		Steps:     make([]StepResult, 0),
	}
}

// AddStep appends a StepResult and updates summary counters.
func (r *SuiteReport) AddStep(step StepResult) {
	r.Steps = append(r.Steps, step)
	switch step.Status {
	case StatusPassed:
		r.Passed++
	case StatusFailed:
		r.Failed++
	case StatusSkipped:
		r.Skipped++
	}
}

// AddCreatedResourceID records a resource ID created during the test run.
func (r *SuiteReport) AddCreatedResourceID(id string) {
	if id == "" {
		return
	}
	r.CreatedResourceIDs = append(r.CreatedResourceIDs, id)
}

// Finalize records the completion timestamp and total elapsed time.
func (r *SuiteReport) Finalize(finishedAt time.Time) {
	r.FinishedAt = finishedAt.UTC()
	r.DurationMs = r.FinishedAt.Sub(r.StartedAt).Milliseconds()
}

// HasFailures reports whether any step failed.
func (r *SuiteReport) HasFailures() bool {
	return r.Failed > 0
}

// FormatSummary renders a human-readable summary table of test results.
func (r *SuiteReport) FormatSummary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "=== Sakura Cloud Enhanced Load Balancer API Test Report ===\n")
	fmt.Fprintf(&b, "Suite: %s | Region: %s | Duration: %dms\n", r.Suite, r.Region, r.DurationMs)
	fmt.Fprintf(&b, "Summary: %d passed, %d failed, %d skipped (total: %d)\n",
		r.Passed, r.Failed, r.Skipped, len(r.Steps))
	b.WriteString("-----------------------------------------------------------\n")
	for _, s := range r.Steps {
		icon := "PASS"
		switch s.Status {
		case StatusFailed:
			icon = "FAIL"
		case StatusSkipped:
			icon = "SKIP"
		}
		fmt.Fprintf(&b, "[%s] %-10s %-32s (%dms)", icon, s.Suite, s.Name, s.DurationMs)
		if s.Detail != "" {
			fmt.Fprintf(&b, " - %s", s.Detail)
		}
		if s.Error != "" {
			fmt.Fprintf(&b, " | error: %s", s.Error)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

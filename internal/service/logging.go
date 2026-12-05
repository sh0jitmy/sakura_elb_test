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
	"io"
	"log/slog"
	"strings"
)

const redactedValue = "[REDACTED]"

var sensitiveKeywords = []string{
	"token",
	"secret",
	"password",
	"private_key",
	"privatekey",
	"authorization",
	"credential",
	"originguard",
	"origin_guard",
}

// SecureJSONHandler wraps slog.JSONHandler to mask sensitive attributes before logging.
type SecureJSONHandler struct {
	slog.Handler
}

// NewSecureJSONHandler creates a JSON slog handler that automatically redacts sensitive fields.
func NewSecureJSONHandler(w io.Writer, level slog.Level) *SecureJSONHandler {
	base := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return &SecureJSONHandler{Handler: base}
}

// Handle redacts any sensitive attributes in the log record before delegating.
func (h *SecureJSONHandler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(maskAttr(a))
		return true
	})
	return h.Handler.Handle(ctx, clean)
}

// WithAttrs returns a new handler with sensitive attributes masked.
func (h *SecureJSONHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	masked := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		masked[i] = maskAttr(a)
	}
	return &SecureJSONHandler{Handler: h.Handler.WithAttrs(masked)}
}

// WithGroup returns a new handler preserving masking inside the group.
func (h *SecureJSONHandler) WithGroup(name string) slog.Handler {
	return &SecureJSONHandler{Handler: h.Handler.WithGroup(name)}
}

func maskAttr(a slog.Attr) slog.Attr {
	if isSensitiveKey(a.Key) {
		return slog.String(a.Key, redactedValue)
	}
	if a.Value.Kind() == slog.KindGroup {
		group := a.Value.Group()
		masked := make([]any, len(group))
		for i, ga := range group {
			masked[i] = maskAttr(ga)
		}
		return slog.Group(a.Key, masked...)
	}
	return a
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, kw := range sensitiveKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

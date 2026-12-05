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

package certutil

import (
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestGenerateSelfSigned(t *testing.T) {
	t.Parallel()

	t.Run("valid common name", func(t *testing.T) {
		t.Parallel()

		bundle, err := GenerateSelfSigned("elb-test.example.com", 24*time.Hour)
		require.NoError(t, err)
		require.NotNil(t, bundle)
		assert.Equal(t, "elb-test.example.com", bundle.CommonName)
		assert.NotEmpty(t, bundle.ServerCertificate)
		assert.NotEmpty(t, bundle.PrivateKey)

		certBlock, _ := pem.Decode([]byte(bundle.ServerCertificate))
		require.NotNil(t, certBlock)
		assert.Equal(t, "CERTIFICATE", certBlock.Type)

		parsedCert, err := x509.ParseCertificate(certBlock.Bytes)
		require.NoError(t, err)
		assert.Equal(t, "elb-test.example.com", parsedCert.Subject.CommonName)
		assert.Contains(t, parsedCert.DNSNames, "elb-test.example.com")

		keyBlock, _ := pem.Decode([]byte(bundle.PrivateKey))
		require.NotNil(t, keyBlock)
		assert.Equal(t, "RSA PRIVATE KEY", keyBlock.Type)

		parsedKey, err := x509.ParsePKCS1PrivateKey(keyBlock.Bytes)
		require.NoError(t, err)
		assert.Equal(t, 2048, parsedKey.N.BitLen())
	})

	t.Run("non-positive duration uses default", func(t *testing.T) {
		t.Parallel()

		bundle, err := GenerateSelfSigned("default-ttl.example.com", 0)
		require.NoError(t, err)
		assert.NotEmpty(t, bundle.ServerCertificate)
	})

	t.Run("empty common name returns error", func(t *testing.T) {
		t.Parallel()

		bundle, err := GenerateSelfSigned("   ", time.Hour)
		require.Error(t, err)
		assert.Nil(t, bundle)
	})
}

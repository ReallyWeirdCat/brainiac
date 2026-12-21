// Copyright (c) 2026 Nikolai Papin
//
// This file is part of Brainiac gamification and education platform
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package security

import (
	"encoding/base32"
	"net/url"
	"testing"
	"time"
)

func TestValidateTOTPAtRFC4226Vectors(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	vectors := []string{
		"755224",
		"287082",
		"359152",
		"969429",
		"338314",
		"254676",
		"287922",
		"162583",
		"399871",
		"520489",
	}

	for counter, code := range vectors {
		now := time.Unix(int64(counter*totpPeriodSeconds), 0)
		matchedAt, ok, err := validateTOTPAt(secret, code, now)
		if err != nil {
			t.Fatalf("counter %d: error = %v", counter, err)
		}
		if !ok {
			t.Fatalf("counter %d: code %s was rejected", counter, code)
		}
		if !matchedAt.Equal(now) {
			t.Errorf("counter %d: matched at %v, want %v", counter, matchedAt, now)
		}
	}
}

func TestValidateTOTPAtInvalidCodes(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	now := time.Unix(30, 0)

	tests := []struct {
		name string
		code string
	}{
		{name: "too short", code: "12345"},
		{name: "too long", code: "1234567"},
		{name: "non numeric", code: "abcdef"},
		{name: "wrong code", code: "000000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok, err := validateTOTPAt(secret, tt.code, now)
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if ok {
				t.Fatal("invalid code was accepted")
			}
		})
	}
}

func TestValidateTOTPAtInvalidSecret(t *testing.T) {
	_, ok, err := validateTOTPAt("not-base32!", "123456", time.Unix(30, 0))
	if err == nil {
		t.Fatal("expected an error for an invalid secret")
	}
	if ok {
		t.Fatal("invalid secret accepted a code")
	}
}

func TestTOTPGenerateSecret(t *testing.T) {
	provider := &totpProvider{}

	secret, err := provider.GenerateSecret()
	if err != nil {
		t.Fatalf("GenerateSecret() error = %v", err)
	}
	if len(secret) != 64 {
		t.Errorf("secret length = %d, want 64", len(secret))
	}
	decoded, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	if len(decoded) != totpSecretBytes {
		t.Errorf("decoded secret length = %d, want %d", len(decoded), totpSecretBytes)
	}

	other, err := provider.GenerateSecret()
	if err != nil {
		t.Fatalf("GenerateSecret() error = %v", err)
	}
	if other == secret {
		t.Error("generated secrets are identical")
	}
}

func TestTOTPProvisioningURI(t *testing.T) {
	provider := &totpProvider{}
	uri := provider.ProvisioningURI("Brainiac", "alice", "SECRET")

	parsed, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("parse URI: %v", err)
	}
	if parsed.Scheme != "otpauth" || parsed.Host != "totp" {
		t.Errorf("URI = %q", uri)
	}
	if parsed.Path != "/Brainiac:alice" {
		t.Errorf("path = %q, want /Brainiac:alice", parsed.Path)
	}
	query := parsed.Query()
	if query.Get("secret") != "SECRET" || query.Get("issuer") != "Brainiac" {
		t.Errorf("query = %v", query)
	}
	if query.Get("algorithm") != "SHA1" || query.Get("digits") != "6" || query.Get("period") != "30" {
		t.Errorf("query = %v", query)
	}
}

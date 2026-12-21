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

package config

import (
	"strings"
	"testing"
	"time"
)

func validConfig() AppConfig {
	var cfg AppConfig
	cfg.SetDefault()
	cfg.Security.JWT.Secret = strings.Repeat("s", 32)
	return cfg
}

func enableSMTP(cfg *AppConfig) {
	cfg.SMTP.Enable = true
	cfg.SMTP.Host = "smtp.example.com"
	cfg.SMTP.Port = 587
	cfg.SMTP.Username = "user"
	cfg.SMTP.Password = "password"
	cfg.SMTP.UseTLS = true
	cfg.SMTP.From = "no-reply@example.com"
	cfg.SMTP.Timeout = 30 * time.Second
}

func TestAppConfigSetDefaultSMTPTimeout(t *testing.T) {
	var cfg AppConfig
	cfg.SetDefault()

	if cfg.SMTP.Timeout != 30*time.Second {
		t.Errorf("SMTP timeout = %v, want 30s", cfg.SMTP.Timeout)
	}
}

func TestAppConfigSetDefaultRegistrationCodeTTL(t *testing.T) {
	var cfg AppConfig
	cfg.SetDefault()

	if cfg.Registration.CodeTTL != 10*time.Minute {
		t.Errorf("registration code TTL = %v, want 10m", cfg.Registration.CodeTTL)
	}
}

func TestAppConfigSetDefaultPasswordResetCodeTTL(t *testing.T) {
	var cfg AppConfig
	cfg.SetDefault()

	if cfg.Security.Passwords.ResetCodeTTL != 10*time.Minute {
		t.Errorf("password reset code TTL = %v, want 10m", cfg.Security.Passwords.ResetCodeTTL)
	}
}

func TestAppConfigValidatePasswordResetCodeTTL(t *testing.T) {
	cfg := validConfig()
	cfg.Security.Passwords.ResetCodeTTL = 0

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error for zero password reset code TTL")
	}
	if !strings.Contains(err.Error(), "password reset code TTL must be greater than 0") {
		t.Errorf("Validate() error = %q", err.Error())
	}
}

func TestAppConfigValidateRegistrationCodeTTL(t *testing.T) {
	cfg := validConfig()
	cfg.Registration.Enable = true
	cfg.Registration.CodeTTL = 0

	err := cfg.Validate()
	if err == nil {
		t.Fatal("Validate() error = nil, want error for zero registration code TTL")
	}
	if !strings.Contains(err.Error(), "registration code TTL must be greater than 0") {
		t.Errorf("Validate() error = %q", err.Error())
	}
}

func TestAppConfigValidateSMTP(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*AppConfig)
		wantErr   string
	}{
		{
			name:      "disabled",
			configure: func(*AppConfig) {},
		},
		{
			name:      "valid",
			configure: enableSMTP,
		},
		{
			name: "valid without authentication",
			configure: func(cfg *AppConfig) {
				enableSMTP(cfg)
				cfg.SMTP.Username = ""
				cfg.SMTP.Password = ""
				cfg.SMTP.UseTLS = false
				cfg.SMTP.Port = 1025
			},
		},
		{
			name: "missing password",
			configure: func(cfg *AppConfig) {
				enableSMTP(cfg)
				cfg.SMTP.Password = ""
			},
			wantErr: "SMTP password not specified",
		},
		{
			name: "missing username",
			configure: func(cfg *AppConfig) {
				enableSMTP(cfg)
				cfg.SMTP.Username = ""
			},
			wantErr: "SMTP username not specified",
		},
		{
			name: "authentication without TLS",
			configure: func(cfg *AppConfig) {
				enableSMTP(cfg)
				cfg.SMTP.UseTLS = false
			},
			wantErr: "SMTP authentication requires TLS",
		},
		{
			name: "implicit TLS on port 465",
			configure: func(cfg *AppConfig) {
				enableSMTP(cfg)
				cfg.SMTP.UseTLS = false
				cfg.SMTP.Port = 465
			},
		},
		{
			name: "invalid from",
			configure: func(cfg *AppConfig) {
				enableSMTP(cfg)
				cfg.SMTP.From = "not-an-address"
			},
			wantErr: "SMTP from address is invalid",
		},
		{
			name: "zero timeout",
			configure: func(cfg *AppConfig) {
				enableSMTP(cfg)
				cfg.SMTP.Timeout = 0
			},
			wantErr: "SMTP timeout must be greater than 0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.configure(&cfg)

			err := cfg.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("Validate() error = nil, want error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Validate() error = %q, want substring %q", err.Error(), tt.wantErr)
			}
		})
	}
}

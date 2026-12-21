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
	"errors"
	"net/mail"
	"time"
)

type AppConfigProvider interface {
	Get() AppConfig
}

const (
	DefaultStorageMaxObjectSize int64 = 64 << 20
	DefaultStorageMaxTotalSize  int64 = 10 << 30
)

type AppConfig struct {
	Registration struct {
		Enable       bool          `yaml:"enable" envconfig:"REGISTRATION_ENABLE"`
		RequireEmail bool          `yaml:"require_email" envconfig:"REGISTRATION_REQUIRE_EMAIL"`
		CodeTTL      time.Duration `yaml:"code_ttl" envconfig:"REGISTRATION_CODE_TTL"`
	} `yaml:"registration"`
	Login struct {
		EnforceEmail bool `yaml:"enforce_email" envconfig:"LOGIN_ENFORCE_EMAIL"`
	} `yaml:"login"`
	Security struct {
		Passwords struct {
			ResetCodeTTL time.Duration `yaml:"reset_code_ttl" envconfig:"SECURITY_PASSWORDS_RESET_CODE_TTL"`
			Compromised  struct {
				CheckPasswords bool   `yaml:"check_compromised_passwords" envconfig:"SECURITY_PASSWORDS_COMPROMISED_CHECK_PASSWORDS"`
				FilePath       string `yaml:"compromised_passwords_file_path" envconfig:"SECURITY_PASSWORDS_COMPROMISED_FILE_PATH"`
				RepoURL        string `yaml:"compromised_passwords_repo_url" envconfig:"SECURITY_PASSWORDS_COMPROMISED_REPO_URL"`
			} `yaml:"compromised"`
		} `yaml:"passwords"`
		JWT struct {
			Secret          string        `yaml:"secret" envconfig:"SECURITY_JWT_SECRET"`
			Issuer          string        `yaml:"issuer" envconfig:"SECURITY_JWT_ISSUER"`
			AccessTokenTTL  time.Duration `yaml:"access_token_ttl" envconfig:"SECURITY_JWT_ACCESS_TOKEN_TTL"`
			RefreshTokenTTL time.Duration `yaml:"refresh_token_ttl" envconfig:"SECURITY_JWT_REFRESH_TOKEN_TTL"`
			TOTPTokenTTL    time.Duration `yaml:"totp_token_ttl" envconfig:"SECURITY_JWT_TOTP_TOKEN_TTL"`
		} `yaml:"jwt"`
	} `yaml:"security"`
	SMTP struct {
		Enable   bool          `yaml:"enable" envconfig:"SMTP_ENABLE"`
		Host     string        `yaml:"host" envconfig:"SMTP_HOST"`
		Port     uint16        `yaml:"port" envconfig:"SMTP_PORT"`
		Username string        `yaml:"username" envconfig:"SMTP_USERNAME"`
		Password string        `yaml:"password" envconfig:"SMTP_PASSWORD"`
		UseTLS   bool          `yaml:"use_tls" envconfig:"SMTP_USE_TLS"`
		From     string        `yaml:"from" envconfig:"SMTP_FROM"`
		Timeout  time.Duration `yaml:"timeout" envconfig:"SMTP_TIMEOUT"`
	} `yaml:"smtp"`
	Database struct {
		URI string `yaml:"uri" envconfig:"DATABASE_URI"`
	} `yaml:"database"`
	Cache struct {
		InMemory bool   `yaml:"in_memory" envconfig:"CACHE_IN_MEMORY"`
		URI      string `yaml:"uri" envconfig:"CACHE_URI"`
	} `yaml:"cache"`
	Server struct {
		Addr string `yaml:"addr" envconfig:"SERVER_ADDR"`
	} `yaml:"server"`
	Storage struct {
		Root          string `yaml:"root" envconfig:"STORAGE_ROOT"`
		BaseURL       string `yaml:"base_url" envconfig:"STORAGE_BASE_URL"`
		SigningSecret string `yaml:"signing_secret" envconfig:"STORAGE_SIGNING_SECRET"`
		MaxObjectSize int64  `yaml:"max_object_size" envconfig:"STORAGE_MAX_OBJECT_SIZE"`
		MaxTotalSize  int64  `yaml:"max_total_size" envconfig:"STORAGE_MAX_TOTAL_SIZE"`
	} `yaml:"storage"`
}

func (a *AppConfig) Validate() error {
	var errs []error

	if a.Security.Passwords.Compromised.CheckPasswords {
		if a.Security.Passwords.Compromised.FilePath == "" {
			errs = append(errs, errors.New("Security.Passwords.Compromised.FilePath not specified. Set valid file path or disable Security.Passwords.Compromised.CheckPasswords"))
		}
	}

	if len(a.Security.JWT.Secret) < 32 {
		errs = append(errs, errors.New("JWT secret is too short or not provided"))
	}

	if a.Security.JWT.RefreshTokenTTL <= a.Security.JWT.AccessTokenTTL {
		errs = append(errs, errors.New("the TTL for a JWT refresh token must be longer than that of the access token"))
	}

	if a.Security.JWT.AccessTokenTTL <= 0 || a.Security.JWT.RefreshTokenTTL <= 0 || a.Security.JWT.TOTPTokenTTL <= 0 {
		errs = append(errs, errors.New("TTL for all tokens must be larger than 0"))
	}
	if a.Security.Passwords.ResetCodeTTL <= 0 {
		errs = append(errs, errors.New("password reset code TTL must be greater than 0"))
	}

	if a.SMTP.Enable {
		if a.SMTP.Host == "" {
			errs = append(errs, errors.New("SMTP host not specified"))
		}
		if a.SMTP.Port == 0 {
			errs = append(errs, errors.New("SMTP port not specified"))
		}
		if a.SMTP.Username != "" && a.SMTP.Password == "" {
			errs = append(errs, errors.New("SMTP password not specified"))
		}
		if a.SMTP.Username == "" && a.SMTP.Password != "" {
			errs = append(errs, errors.New("SMTP username not specified"))
		}
		if (a.SMTP.Username != "" || a.SMTP.Password != "") && !a.SMTP.UseTLS && a.SMTP.Port != 465 {
			errs = append(errs, errors.New("SMTP authentication requires TLS"))
		}
		if a.SMTP.From == "" {
			errs = append(errs, errors.New("SMTP from not specified"))
		} else if _, err := mail.ParseAddress(a.SMTP.From); err != nil {
			errs = append(errs, errors.New("SMTP from address is invalid"))
		}
		if a.SMTP.Timeout <= 0 {
			errs = append(errs, errors.New("SMTP timeout must be greater than 0"))
		}
	}

	if a.Registration.Enable && a.Registration.CodeTTL <= 0 {
		errs = append(errs, errors.New("registration code TTL must be greater than 0"))
	}

	if a.Database.URI == "" {
		errs = append(errs, errors.New("database URI not specified"))
	}

	if !a.Cache.InMemory {
		if a.Cache.URI == "" {
			errs = append(errs, errors.New("Cache.InMemory was set to false, but cache URI is not specified."))
		}
	}

	if len(errs) == 0 {
		return nil
	}

	return errors.Join(errs...)
}

func (a *AppConfig) SetDefault() {
	a.Registration.Enable = false
	a.Registration.RequireEmail = false
	a.Registration.CodeTTL = 10 * time.Minute

	a.Login.EnforceEmail = false

	a.Security.Passwords.Compromised.CheckPasswords = false
	a.Security.Passwords.Compromised.FilePath = ""
	a.Security.Passwords.Compromised.RepoURL = ""
	a.Security.Passwords.ResetCodeTTL = 10 * time.Minute

	a.Security.JWT.Issuer = "brainiac"
	// No default secret. Validate() rejects an empty/short secret, so the
	// operator must provide one explicitly. This keeps defaults deterministic
	// (testable) and avoids silently generating a secret that would invalidate
	// every token when config.yaml is not persisted across restarts.
	a.Security.JWT.Secret = ""
	a.Security.JWT.TOTPTokenTTL = time.Minute * 10
	a.Security.JWT.AccessTokenTTL = time.Minute * 3
	a.Security.JWT.RefreshTokenTTL = time.Hour * 24 * 7

	a.SMTP.Enable = false
	a.SMTP.Host = "example.com"
	a.SMTP.Port = 465
	a.SMTP.Username = "user"
	a.SMTP.Password = "password"
	a.SMTP.UseTLS = true
	a.SMTP.From = "user@example.com"
	a.SMTP.Timeout = 30 * time.Second

	a.Database.URI = "postgres://user:password@localhost:5432/dbname"

	a.Cache.InMemory = true
	a.Cache.URI = "redis://user:password@localhost:6379/0"

	a.Server.Addr = ":8080"

	a.Storage.Root = ""
	a.Storage.BaseURL = ""
	a.Storage.SigningSecret = ""
	a.Storage.MaxObjectSize = DefaultStorageMaxObjectSize
	a.Storage.MaxTotalSize = DefaultStorageMaxTotalSize
}

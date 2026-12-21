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

package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

func TestTOTPSetupSuccess(t *testing.T) {
	f := newAuthFixture()
	f.users.user = activeTestUser()
	cache := &fakeTOTPSecretCache{}
	usecase := NewTOTPSetupUsecase(f.uowProvider, cache, f.totp)

	response, err := usecase.Execute(context.Background(), TOTPSetupRequest{UserGUID: testUserGUID})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if len(response.Secret) != 64 {
		t.Errorf("secret length = %d, want 64", len(response.Secret))
	}
	if response.ProvisioningURI == "" {
		t.Error("provisioning URI is empty")
	}
	if cache.setCalls != 1 || cache.key != testUserGUID {
		t.Errorf("cache set calls = %d, key = %q", cache.setCalls, cache.key)
	}
	if cache.ttl != totpSetupTTL {
		t.Errorf("cache ttl = %v, want %v", cache.ttl, totpSetupTTL)
	}
	if f.totp.provisioningCalls != 1 || f.totp.issuer != totpIssuer || f.totp.account != "alice" {
		t.Errorf("provisioning args = %q, %q, %q", f.totp.issuer, f.totp.account, f.totp.uriSecret)
	}
	if f.totp.uriSecret != response.Secret {
		t.Errorf("provisioning secret = %q, want %q", f.totp.uriSecret, response.Secret)
	}
}

func TestTOTPSetupErrors(t *testing.T) {
	generateErr := errors.New("random source unavailable")

	tests := []struct {
		name    string
		setup   func(*authFixture, *fakeTOTPSecretCache)
		wantErr error
	}{
		{
			name: "already enabled",
			setup: func(f *authFixture, _ *fakeTOTPSecretCache) {
				f.totpSecrets.secret = &entity.TOTPSecret{}
			},
			wantErr: ErrTOTPAlreadyEnabled,
		},
		{
			name: "missing user",
			setup: func(f *authFixture, _ *fakeTOTPSecretCache) {
				f.users.getErr = repository.ErrEntityNotFound
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "suspended user",
			setup: func(f *authFixture, _ *fakeTOTPSecretCache) {
				f.suspensions.suspension = &entity.AppUserSuspension{}
			},
			wantErr: ErrAccountSuspended,
		},
		{
			name: "secret generation failure",
			setup: func(f *authFixture, _ *fakeTOTPSecretCache) {
				f.totp.generateErr = generateErr
			},
			wantErr: generateErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAuthFixture()
			f.users.user = activeTestUser()
			cache := &fakeTOTPSecretCache{}
			tt.setup(f, cache)
			usecase := NewTOTPSetupUsecase(f.uowProvider, cache, f.totp)

			_, err := usecase.Execute(context.Background(), TOTPSetupRequest{UserGUID: testUserGUID})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if cache.setCalls != 0 {
				t.Error("failed setup stored a pending secret")
			}
		})
	}
}

func TestTOTPEnableSuccess(t *testing.T) {
	f := newAuthFixture()
	f.users.user = activeTestUser()
	cache := &fakeTOTPSecretCache{secret: &entity.TOTPSecret{
		AppUserGUID:  valueobject.GUID(testUserGUID),
		SecretBase32: strings.Repeat("A", 64),
	}}
	f.totp.ok = true
	f.totp.matchedAt = time.Now().Truncate(30 * time.Second)
	usecase := NewTOTPEnableUsecase(f.uowProvider, cache, f.totp, f.logger)

	if err := usecase.Execute(context.Background(), TOTPEnableRequest{
		UserGUID: testUserGUID,
		TOTPCode: "123456",
	}); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if f.totpSecrets.createCalls != 1 {
		t.Errorf("TOTP secret create calls = %d, want 1", f.totpSecrets.createCalls)
	}
	if f.totpSecrets.secret == nil || f.totpSecrets.secret.LastUsedAt == nil {
		t.Fatal("TOTP secret was not stored with last-used time")
	}
	if !f.totpSecrets.secret.LastUsedAt.Equal(f.totp.matchedAt) {
		t.Errorf("last used at = %v, want %v", f.totpSecrets.secret.LastUsedAt, f.totp.matchedAt)
	}
	if f.uow.commitCalls != 1 {
		t.Errorf("commit calls = %d, want 1", f.uow.commitCalls)
	}
	if cache.deleteCalls != 1 {
		t.Errorf("pending cache delete calls = %d, want 1", cache.deleteCalls)
	}
	if f.logger.containsArg("alice") {
		t.Error("logs contain plain personal data")
	}
}

func TestTOTPEnableErrors(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*authFixture, *fakeTOTPSecretCache)
		wantErr error
	}{
		{
			name: "setup not started",
			setup: func(_ *authFixture, cache *fakeTOTPSecretCache) {
				cache.secret = nil
			},
			wantErr: ErrTOTPSetupExpired,
		},
		{
			name: "invalid code",
			setup: func(f *authFixture, _ *fakeTOTPSecretCache) {
				f.totp.ok = false
			},
			wantErr: ErrInvalidTOTPCode,
		},
		{
			name: "already enabled",
			setup: func(f *authFixture, _ *fakeTOTPSecretCache) {
				f.totpSecrets.secret = &entity.TOTPSecret{}
			},
			wantErr: ErrTOTPAlreadyEnabled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAuthFixture()
			f.users.user = activeTestUser()
			cache := &fakeTOTPSecretCache{secret: &entity.TOTPSecret{
				AppUserGUID:  valueobject.GUID(testUserGUID),
				SecretBase32: strings.Repeat("A", 64),
			}}
			f.totp.ok = true
			f.totp.matchedAt = time.Now().Truncate(30 * time.Second)
			tt.setup(f, cache)
			usecase := NewTOTPEnableUsecase(f.uowProvider, cache, f.totp, f.logger)

			err := usecase.Execute(context.Background(), TOTPEnableRequest{
				UserGUID: testUserGUID,
				TOTPCode: "123456",
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if f.totpSecrets.createCalls != 0 {
				t.Error("failed enable stored a TOTP secret")
			}
		})
	}
}

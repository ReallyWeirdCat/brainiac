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
	"testing"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

func newTOTPConfirmFixture() *authFixture {
	f := newAuthFixture()
	f.users.user = activeTestUser()
	f.tokens.totpClaims = &ports.TokenClaims{
		UserGUID: testUserGUID,
		Scope:    ports.ScopeTOTP,
	}
	f.totp.ok = true
	f.totp.matchedAt = time.Now().Truncate(30 * time.Second)
	f.totpSecrets.secret = &entity.TOTPSecret{
		AppUserGUID:  valueobject.GUID(testUserGUID),
		SecretBase32: "SECRET",
	}
	return f
}

func TestConfirmTOTPSuccess(t *testing.T) {
	f := newTOTPConfirmFixture()
	usecase := NewConfirmTOTPUsecase(f.uowProvider, f.guids, f.tokens, f.totp, f.config)

	response, err := usecase.Execute(context.Background(), ConfirmTOTPRequest{
		TempTOTPToken: "temp-token",
		TOTPCode:      "123456",
		ClientIP:      "192.0.2.1",
		UserAgent:     "test-agent",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if response.AccessToken != "access-token" || response.RefreshToken != "refresh-token" {
		t.Errorf("tokens = %q / %q", response.AccessToken, response.RefreshToken)
	}
	if f.totp.secret != "SECRET" || f.totp.code != "123456" {
		t.Errorf("TOTP validate args = %q, %q", f.totp.secret, f.totp.code)
	}
	if f.totpSecrets.updateCalls != 1 {
		t.Errorf("TOTP secret updates = %d, want 1", f.totpSecrets.updateCalls)
	}
	if f.totpSecrets.secret.LastUsedAt == nil || !f.totpSecrets.secret.LastUsedAt.Equal(f.totp.matchedAt) {
		t.Errorf("last used at = %v, want %v", f.totpSecrets.secret.LastUsedAt, f.totp.matchedAt)
	}
	if f.sessions.createCalls != 1 {
		t.Errorf("session create calls = %d, want 1", f.sessions.createCalls)
	}
	if f.uow.commitCalls != 1 {
		t.Errorf("commit calls = %d, want 1", f.uow.commitCalls)
	}
}

func TestConfirmTOTPErrors(t *testing.T) {
	tokenErr := errors.New("bad token")
	totpErr := errors.New("totp backend unavailable")

	tests := []struct {
		name      string
		setup     func(*authFixture)
		wantErr   error
		wantIsErr error
		wantBegin bool
	}{
		{
			name: "invalid token",
			setup: func(f *authFixture) {
				f.tokens.validateTOTPErr = tokenErr
			},
			wantErr: ErrInvalidTOTPToken,
		},
		{
			name: "missing user claim",
			setup: func(f *authFixture) {
				f.tokens.totpClaims = &ports.TokenClaims{Scope: ports.ScopeTOTP}
			},
			wantErr: ErrInvalidTOTPToken,
		},
		{
			name: "user not found",
			setup: func(f *authFixture) {
				f.users.getErr = repository.ErrEntityNotFound
			},
			wantErr:   ErrInvalidTOTPToken,
			wantBegin: true,
		},
		{
			name: "user not activated",
			setup: func(f *authFixture) {
				f.users.user.ActivatedAt = nil
			},
			wantErr:   ErrAccountNotActivated,
			wantBegin: true,
		},
		{
			name: "user suspended",
			setup: func(f *authFixture) {
				f.suspensions.suspension = &entity.AppUserSuspension{}
			},
			wantErr:   ErrAccountSuspended,
			wantBegin: true,
		},
		{
			name: "no TOTP secret",
			setup: func(f *authFixture) {
				f.totpSecrets.secret = nil
			},
			wantErr:   ErrInvalidTOTPCode,
			wantBegin: true,
		},
		{
			name: "invalid code",
			setup: func(f *authFixture) {
				f.totp.ok = false
			},
			wantErr:   ErrInvalidTOTPCode,
			wantBegin: true,
		},
		{
			name: "replayed code",
			setup: func(f *authFixture) {
				lastUsed := f.totp.matchedAt
				f.totpSecrets.secret.LastUsedAt = &lastUsed
			},
			wantErr:   ErrInvalidTOTPCode,
			wantBegin: true,
		},
		{
			name: "TOTP validation failure",
			setup: func(f *authFixture) {
				f.totp.err = totpErr
			},
			wantErr:   totpErr,
			wantIsErr: totpErr,
			wantBegin: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newTOTPConfirmFixture()
			tt.setup(f)
			usecase := NewConfirmTOTPUsecase(f.uowProvider, f.guids, f.tokens, f.totp, f.config)

			_, err := usecase.Execute(context.Background(), ConfirmTOTPRequest{
				TempTOTPToken: "temp-token",
				TOTPCode:      "123456",
			})
			if tt.wantIsErr != nil {
				if !errors.Is(err, tt.wantIsErr) {
					t.Fatalf("error = %v, want wrapped %v", err, tt.wantIsErr)
				}
			} else if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if (f.uowProvider.beginCalls > 0) != tt.wantBegin {
				t.Errorf("begin calls = %d, wantBegin=%v", f.uowProvider.beginCalls, tt.wantBegin)
			}
			if f.sessions.createCalls != 0 {
				t.Error("failed TOTP confirmation created a session")
			}
		})
	}
}

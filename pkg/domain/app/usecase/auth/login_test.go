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

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

const testUserGUID = "11111111-1111-1111-1111-111111111111"

func activeTestUser() *entity.AppUser {
	activatedAt := time.Now().Add(-time.Hour)
	return &entity.AppUser{
		GUID:        valueobject.GUID(testUserGUID),
		Username:    valueobject.Username("alice"),
		ActivatedAt: &activatedAt,
	}
}

func newTestLoginUsecase(f *authFixture) *LoginUsecase {
	usecase := NewLoginUsecase(f.uowProvider, f.hasher, f.guids, f.tokens, f.config)
	usecase.delay = func(context.Context) {}
	return usecase
}

func TestLoginSuccess(t *testing.T) {
	f := newAuthFixture()
	f.users.user = activeTestUser()
	f.credentials.credential = &entity.AppUserCredential{
		AppUserGUID:  valueobject.GUID(testUserGUID),
		PasswordHash: "password-hash",
	}

	usecase := newTestLoginUsecase(f)
	response, err := usecase.Execute(context.Background(), LoginRequest{
		Username:  "alice",
		Password:  "Abcdef1!",
		ClientIP:  "192.0.2.1",
		UserAgent: "test-agent",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if response.AccessToken != "access-token" || response.RefreshToken != "refresh-token" {
		t.Errorf("tokens = %q / %q", response.AccessToken, response.RefreshToken)
	}
	if response.TOTPRequired {
		t.Error("TOTP should not be required")
	}
	if f.hasher.compareCalls != 1 {
		t.Errorf("compare calls = %d, want 1", f.hasher.compareCalls)
	}
	if f.uow.commitCalls != 1 {
		t.Errorf("commit calls = %d, want 1", f.uow.commitCalls)
	}
	if f.sessions.createCalls != 1 {
		t.Fatalf("session create calls = %d, want 1", f.sessions.createCalls)
	}
	session := f.sessions.session
	if session.AppUserGUID != valueobject.GUID(testUserGUID) {
		t.Errorf("session user guid = %q", session.AppUserGUID)
	}
	if session.LastIPV4 == nil || *session.LastIPV4 != "192.0.2.1" {
		t.Errorf("session IPv4 = %v", session.LastIPV4)
	}
	if session.LastAgent == nil || *session.LastAgent != "test-agent" {
		t.Errorf("session agent = %v", session.LastAgent)
	}
	if session.ExpireAt == nil {
		t.Fatal("session has no expiry")
	}
	if remaining := time.Until(*session.ExpireAt); remaining < 50*time.Minute || remaining > time.Hour {
		t.Errorf("session remaining expiry = %v, want about 1h", remaining)
	}
}

func TestLoginErrors(t *testing.T) {
	tests := []struct {
		name        string
		request     LoginRequest
		setup       func(*authFixture)
		wantErr     error
		wantCompare int
	}{
		{
			name:    "invalid username",
			request: LoginRequest{Username: "a!", Password: "Abcdef1!"},
			wantErr: ErrInvalidCredentials,
		},
		{
			name:    "empty password",
			request: LoginRequest{Username: "alice", Password: ""},
			wantErr: ErrInvalidCredentials,
		},
		{
			name:    "unknown user",
			request: LoginRequest{Username: "alice", Password: "Abcdef1!"},
			setup: func(f *authFixture) {
				f.users.getByUsernameErr = repository.ErrEntityNotFound
			},
			wantErr:     ErrInvalidCredentials,
			wantCompare: 1,
		},
		{
			name:    "wrong password",
			request: LoginRequest{Username: "alice", Password: "wrong"},
			setup: func(f *authFixture) {
				f.users.user = activeTestUser()
				f.credentials.credential = &entity.AppUserCredential{PasswordHash: "hash"}
				f.hasher.compareErr = errors.New("mismatch")
			},
			wantErr:     ErrInvalidCredentials,
			wantCompare: 1,
		},
		{
			name:    "missing credential",
			request: LoginRequest{Username: "alice", Password: "Abcdef1!"},
			setup: func(f *authFixture) {
				f.users.user = activeTestUser()
				f.credentials.getErr = repository.ErrEntityNotFound
			},
			wantErr:     ErrInvalidCredentials,
			wantCompare: 1,
		},
		{
			name:    "unactivated user",
			request: LoginRequest{Username: "alice", Password: "Abcdef1!"},
			setup: func(f *authFixture) {
				user := activeTestUser()
				user.ActivatedAt = nil
				f.users.user = user
				f.credentials.credential = &entity.AppUserCredential{PasswordHash: "hash"}
			},
			wantErr:     ErrAccountNotActivated,
			wantCompare: 1,
		},
		{
			name:    "suspended user",
			request: LoginRequest{Username: "alice", Password: "Abcdef1!"},
			setup: func(f *authFixture) {
				f.users.user = activeTestUser()
				f.credentials.credential = &entity.AppUserCredential{PasswordHash: "hash"}
				f.suspensions.suspension = &entity.AppUserSuspension{}
			},
			wantErr:     ErrAccountSuspended,
			wantCompare: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAuthFixture()
			if tt.setup != nil {
				tt.setup(f)
			}
			usecase := newTestLoginUsecase(f)

			_, err := usecase.Execute(context.Background(), tt.request)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if f.hasher.compareCalls != tt.wantCompare {
				t.Errorf("compare calls = %d, want %d", f.hasher.compareCalls, tt.wantCompare)
			}
			if f.sessions.createCalls != 0 {
				t.Error("failed login created a session")
			}
		})
	}
}

func TestLoginTOTPRequired(t *testing.T) {
	f := newAuthFixture()
	f.users.user = activeTestUser()
	f.credentials.credential = &entity.AppUserCredential{PasswordHash: "hash"}
	f.totpSecrets.secret = &entity.TOTPSecret{
		AppUserGUID:  valueobject.GUID(testUserGUID),
		SecretBase32: "SECRET",
	}
	usecase := newTestLoginUsecase(f)

	response, err := usecase.Execute(context.Background(), LoginRequest{
		Username: "alice",
		Password: "Abcdef1!",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !response.TOTPRequired || response.TempTOTPToken != "totp-token" {
		t.Errorf("response = %+v, want TOTP required with token", response)
	}
	if response.AccessToken != "" || response.RefreshToken != "" {
		t.Error("TOTP-required login issued session tokens")
	}
	if f.sessions.createCalls != 0 {
		t.Error("TOTP-required login created a session")
	}
	if f.tokens.issueTOTPCalls != 1 || f.tokens.issueAccessCalls != 0 {
		t.Errorf("token issue calls: totp=%d access=%d", f.tokens.issueTOTPCalls, f.tokens.issueAccessCalls)
	}
}

func TestLoginUsesSecurityDelay(t *testing.T) {
	f := newAuthFixture()
	usecase := NewLoginUsecase(f.uowProvider, f.hasher, f.guids, f.tokens, f.config)
	delayCalled := false
	usecase.delay = func(context.Context) {
		delayCalled = true
	}

	_, err := usecase.Execute(context.Background(), LoginRequest{Username: "a!", Password: ""})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("error = %v, want ErrInvalidCredentials", err)
	}
	if !delayCalled {
		t.Error("security delay was not called")
	}
}

func TestLoginStopsOnCanceledContext(t *testing.T) {
	f := newAuthFixture()
	usecase := newTestLoginUsecase(f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := usecase.Execute(ctx, LoginRequest{
		Username: "alice",
		Password: "Abcdef1!",
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if f.uowProvider.beginCalls != 0 {
		t.Error("canceled login started a transaction")
	}
}

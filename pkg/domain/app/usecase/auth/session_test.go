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

const testSessionGUID = "22222222-2222-2222-2222-222222222222"

func sessionTestFixture() *authFixture {
	f := newAuthFixture()
	expireAt := time.Now().Add(time.Hour)
	f.users.user = activeTestUser()
	f.sessions.session = &entity.AppUserSession{
		GUID:        valueobject.GUID(testSessionGUID),
		AppUserGUID: valueobject.GUID(testUserGUID),
		LastSeenAt:  time.Now().Add(-time.Minute),
		ExpireAt:    &expireAt,
	}
	f.tokens.accessClaims = &ports.TokenClaims{
		UserGUID:    testUserGUID,
		SessionGUID: testSessionGUID,
		Scope:       ports.ScopeAccess,
	}
	f.tokens.refreshClaims = &ports.TokenClaims{
		UserGUID:    testUserGUID,
		SessionGUID: testSessionGUID,
		Scope:       ports.ScopeRefresh,
	}
	return f
}

func TestAuthenticateSuccess(t *testing.T) {
	f := sessionTestFixture()
	usecase := NewAuthenticateUsecase(f.uowProvider, f.tokens)

	principal, err := usecase.Execute(context.Background(), AuthenticateRequest{AccessToken: "access-token"})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if principal.UserGUID != testUserGUID || principal.SessionGUID != testSessionGUID || principal.Username != "alice" {
		t.Errorf("principal = %+v", principal)
	}
	if f.tokens.validateAccessCalls != 1 {
		t.Errorf("validate access calls = %d, want 1", f.tokens.validateAccessCalls)
	}
	if f.sessions.getCalls != 1 {
		t.Errorf("session get calls = %d, want 1", f.sessions.getCalls)
	}
}

func TestAuthenticateErrors(t *testing.T) {
	tokenErr := errors.New("invalid signature")

	tests := []struct {
		name    string
		setup   func(*authFixture)
		wantErr error
	}{
		{
			name: "invalid token",
			setup: func(f *authFixture) {
				f.tokens.validateAccessErr = tokenErr
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "missing session claim",
			setup: func(f *authFixture) {
				f.tokens.accessClaims = &ports.TokenClaims{UserGUID: testUserGUID, Scope: ports.ScopeAccess}
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "missing session",
			setup: func(f *authFixture) {
				f.sessions.getErr = repository.ErrEntityNotFound
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "expired session",
			setup: func(f *authFixture) {
				expired := time.Now().Add(-time.Minute)
				f.sessions.session.ExpireAt = &expired
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "session belongs to another user",
			setup: func(f *authFixture) {
				f.sessions.session.AppUserGUID = valueobject.GUID("33333333-3333-3333-3333-333333333333")
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "missing user",
			setup: func(f *authFixture) {
				f.users.getErr = repository.ErrEntityNotFound
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "unactivated user",
			setup: func(f *authFixture) {
				f.users.user.ActivatedAt = nil
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "suspended user",
			setup: func(f *authFixture) {
				f.suspensions.suspension = &entity.AppUserSuspension{}
			},
			wantErr: ErrAccountSuspended,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := sessionTestFixture()
			tt.setup(f)
			usecase := NewAuthenticateUsecase(f.uowProvider, f.tokens)

			_, err := usecase.Execute(context.Background(), AuthenticateRequest{AccessToken: "access-token"})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestRefreshSessionSuccess(t *testing.T) {
	f := sessionTestFixture()
	usecase := NewRefreshSessionUsecase(f.uowProvider, f.tokens)

	response, err := usecase.Execute(context.Background(), RefreshRequest{RefreshToken: "refresh-token"})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if response.AccessToken != "access-token" {
		t.Errorf("access token = %q", response.AccessToken)
	}
	if f.tokens.validateRefreshCalls != 1 || f.tokens.issueAccessCalls != 1 {
		t.Errorf("token calls: validate=%d issue=%d", f.tokens.validateRefreshCalls, f.tokens.issueAccessCalls)
	}
	if f.sessions.saveCalls != 1 {
		t.Errorf("session save calls = %d, want 1", f.sessions.saveCalls)
	}
	if f.uow.commitCalls != 1 {
		t.Errorf("commit calls = %d, want 1", f.uow.commitCalls)
	}
	if !f.sessions.session.LastSeenAt.After(time.Now().Add(-time.Minute)) {
		t.Error("session last seen was not updated")
	}
}

func TestRefreshSessionErrors(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*authFixture)
		wantErr error
	}{
		{
			name: "invalid refresh token",
			setup: func(f *authFixture) {
				f.tokens.validateRefreshErr = errors.New("invalid")
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "invalid session",
			setup: func(f *authFixture) {
				f.sessions.getErr = repository.ErrEntityNotFound
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "expired session",
			setup: func(f *authFixture) {
				expired := time.Now().Add(-time.Minute)
				f.sessions.session.ExpireAt = &expired
			},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "suspended user",
			setup: func(f *authFixture) {
				f.suspensions.suspension = &entity.AppUserSuspension{}
			},
			wantErr: ErrAccountSuspended,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := sessionTestFixture()
			tt.setup(f)
			usecase := NewRefreshSessionUsecase(f.uowProvider, f.tokens)

			_, err := usecase.Execute(context.Background(), RefreshRequest{RefreshToken: "refresh-token"})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if f.sessions.saveCalls != 0 {
				t.Error("failed refresh updated the session")
			}
		})
	}
}

func TestLogout(t *testing.T) {
	f := sessionTestFixture()
	usecase := NewLogoutUsecase(f.uowProvider)

	if err := usecase.Execute(context.Background(), testSessionGUID); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if f.sessions.deleteCalls != 1 || f.sessions.deletedGUID != valueobject.GUID(testSessionGUID) {
		t.Errorf("delete calls = %d, guid = %q", f.sessions.deleteCalls, f.sessions.deletedGUID)
	}

	if err := usecase.Execute(context.Background(), "not-a-guid"); !errors.Is(err, ErrSessionInvalid) {
		t.Errorf("invalid guid error = %v, want ErrSessionInvalid", err)
	}
}

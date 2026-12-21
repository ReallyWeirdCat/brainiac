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

func passwordResetFixture(t *testing.T) (*authFixture, *fakePendingPasswordResetCache, *fakeEmailSender, entity.PendingPasswordReset) {
	t.Helper()

	f := newAuthFixture()
	f.users.user = activeTestUser()
	f.credentials.credential = &entity.AppUserCredential{
		AppUserGUID:  valueobject.GUID(testUserGUID),
		PasswordHash: "old-hash",
	}
	pending, err := entity.NewPendingPasswordReset(valueobject.GUID(testUserGUID), 5*time.Minute)
	if err != nil {
		t.Fatalf("create pending password reset: %v", err)
	}
	cache := &fakePendingPasswordResetCache{acquired: true, pending: &pending}
	emailSender := &fakeEmailSender{}
	return f, cache, emailSender, pending
}

func TestPasswordResetBeginSuccess(t *testing.T) {
	f, cache, emailSender, _ := passwordResetFixture(t)
	usecase := NewPasswordResetBeginUsecase(f.uowProvider, cache, emailSender, f.logger, f.config)
	usecase.delay = func(context.Context) {}

	_, err := usecase.Execute(context.Background(), PasswordResetBeginRequest{Email: "alice@example.com"})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if cache.setCalls != 1 || cache.key != "alice@example.com" {
		t.Errorf("cache set calls = %d, key = %q", cache.setCalls, cache.key)
	}
	if cache.pending == nil || cache.pending.UserGUID != valueobject.GUID(testUserGUID) {
		t.Fatalf("pending reset = %+v", cache.pending)
	}
	if cache.ttl != 5*time.Minute {
		t.Errorf("cache ttl = %v, want 5m", cache.ttl)
	}
	if emailSender.calls != 1 || len(emailSender.request.To) != 1 || emailSender.request.To[0] != "alice@example.com" {
		t.Errorf("email request = %+v", emailSender.request)
	}
	if !strings.Contains(emailSender.request.Body, cache.pending.Code.String()) {
		t.Error("email body does not contain the reset code")
	}
	if f.logger.containsArg("alice@example.com") || f.logger.containsArg("alice") {
		t.Error("logs contain plain personal data")
	}
}

func TestPasswordResetBeginDoesNotRevealUnknownEmail(t *testing.T) {
	f, cache, emailSender, _ := passwordResetFixture(t)
	f.credentials.err = repository.ErrEntityNotFound
	usecase := NewPasswordResetBeginUsecase(f.uowProvider, cache, emailSender, f.logger, f.config)
	usecase.delay = func(context.Context) {}

	_, err := usecase.Execute(context.Background(), PasswordResetBeginRequest{Email: "unknown@example.com"})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if cache.setCalls != 0 || emailSender.calls != 0 {
		t.Error("unknown email caused side effects")
	}
}

func TestPasswordResetBeginSuppressesDuplicateCode(t *testing.T) {
	f, cache, emailSender, _ := passwordResetFixture(t)
	cache.acquired = false
	usecase := NewPasswordResetBeginUsecase(f.uowProvider, cache, emailSender, f.logger, f.config)
	usecase.delay = func(context.Context) {}

	_, err := usecase.Execute(context.Background(), PasswordResetBeginRequest{Email: "alice@example.com"})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if emailSender.calls != 0 {
		t.Error("duplicate reset code sent an email")
	}
}

func TestPasswordResetBeginEmailFailureCleansUp(t *testing.T) {
	f, cache, emailSender, _ := passwordResetFixture(t)
	sendErr := errors.New("mail failed")
	emailSender.err = sendErr
	usecase := NewPasswordResetBeginUsecase(f.uowProvider, cache, emailSender, f.logger, f.config)
	usecase.delay = func(context.Context) {}

	_, err := usecase.Execute(context.Background(), PasswordResetBeginRequest{Email: "alice@example.com"})
	if !errors.Is(err, sendErr) {
		t.Fatalf("error = %v, want wrapped %v", err, sendErr)
	}
	if cache.deleteCalls != 1 {
		t.Errorf("cache delete calls = %d, want 1", cache.deleteCalls)
	}
}

func TestPasswordResetFinishSuccess(t *testing.T) {
	f, cache, _, pending := passwordResetFixture(t)
	checker := &fakeCompromisedPasswordChecker{}
	usecase := NewPasswordResetFinishUsecase(f.uowProvider, cache, f.hasher, checker, f.logger)

	err := usecase.Execute(context.Background(), PasswordResetFinishRequest{
		Email:            "alice@example.com",
		ConfirmationCode: pending.Code.String(),
		NewPassword:      "NewPass1!",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if f.credentials.saveCalls != 1 {
		t.Errorf("credential save calls = %d, want 1", f.credentials.saveCalls)
	}
	if f.credentials.credential.PasswordHash != "hashed-password" {
		t.Errorf("password hash = %q", f.credentials.credential.PasswordHash)
	}
	if f.sessions.deleteAllCalls != 1 || f.sessions.deletedAllGUID != valueobject.GUID(testUserGUID) {
		t.Errorf("session invalidation: calls=%d guid=%q", f.sessions.deleteAllCalls, f.sessions.deletedAllGUID)
	}
	if f.uow.commitCalls != 1 {
		t.Errorf("commit calls = %d, want 1", f.uow.commitCalls)
	}
	if cache.deleteCalls != 1 {
		t.Errorf("cache delete calls = %d, want 1", cache.deleteCalls)
	}
	if f.logger.containsArg("alice@example.com") || f.logger.containsArg("alice") {
		t.Error("logs contain plain personal data")
	}
}

func TestPasswordResetFinishErrors(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*authFixture, *fakePendingPasswordResetCache, *fakeCompromisedPasswordChecker)
		request func(entity.PendingPasswordReset) PasswordResetFinishRequest
		wantErr error
	}{
		{
			name: "invalid code",
			request: func(pending entity.PendingPasswordReset) PasswordResetFinishRequest {
				code := "000000"
				if pending.Code.String() == code {
					code = "111111"
				}
				return PasswordResetFinishRequest{Email: "alice@example.com", ConfirmationCode: code, NewPassword: "NewPass1!"}
			},
			wantErr: ErrPasswordResetCodeInvalid,
		},
		{
			name: "too many attempts",
			setup: func(_ *authFixture, cache *fakePendingPasswordResetCache, _ *fakeCompromisedPasswordChecker) {
				cache.pending.Attempts = maxPasswordResetAttempts - 1
			},
			request: func(pending entity.PendingPasswordReset) PasswordResetFinishRequest {
				code := "000000"
				if pending.Code.String() == code {
					code = "111111"
				}
				return PasswordResetFinishRequest{Email: "alice@example.com", ConfirmationCode: code, NewPassword: "NewPass1!"}
			},
			wantErr: ErrTooManyAttempts,
		},
		{
			name: "compromised password",
			setup: func(_ *authFixture, _ *fakePendingPasswordResetCache, checker *fakeCompromisedPasswordChecker) {
				checker.compromised = true
			},
			request: func(pending entity.PendingPasswordReset) PasswordResetFinishRequest {
				return PasswordResetFinishRequest{Email: "alice@example.com", ConfirmationCode: pending.Code.String(), NewPassword: "NewPass1!"}
			},
			wantErr: valueobject.ErrCompromisedPassword,
		},
		{
			name: "weak password",
			request: func(pending entity.PendingPasswordReset) PasswordResetFinishRequest {
				return PasswordResetFinishRequest{Email: "alice@example.com", ConfirmationCode: pending.Code.String(), NewPassword: "weak"}
			},
			wantErr: valueobject.ErrWeakPassword,
		},
		{
			name: "missing pending reset",
			setup: func(_ *authFixture, cache *fakePendingPasswordResetCache, _ *fakeCompromisedPasswordChecker) {
				cache.pending = nil
			},
			request: func(pending entity.PendingPasswordReset) PasswordResetFinishRequest {
				return PasswordResetFinishRequest{Email: "alice@example.com", ConfirmationCode: pending.Code.String(), NewPassword: "NewPass1!"}
			},
			wantErr: ErrPasswordResetCodeInvalid,
		},
		{
			name: "credential disappeared",
			setup: func(f *authFixture, _ *fakePendingPasswordResetCache, _ *fakeCompromisedPasswordChecker) {
				f.credentials.err = repository.ErrEntityNotFound
			},
			request: func(pending entity.PendingPasswordReset) PasswordResetFinishRequest {
				return PasswordResetFinishRequest{Email: "alice@example.com", ConfirmationCode: pending.Code.String(), NewPassword: "NewPass1!"}
			},
			wantErr: ErrPasswordResetCodeInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, cache, _, pending := passwordResetFixture(t)
			checker := &fakeCompromisedPasswordChecker{}
			if tt.setup != nil {
				tt.setup(f, cache, checker)
			}
			usecase := NewPasswordResetFinishUsecase(f.uowProvider, cache, f.hasher, checker, f.logger)

			err := usecase.Execute(context.Background(), tt.request(pending))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if f.credentials.saveCalls != 0 {
				t.Error("failed reset saved the credential")
			}
			if f.sessions.deleteAllCalls != 0 {
				t.Error("failed reset invalidated sessions")
			}
		})
	}
}

func TestPasswordChangeSuccess(t *testing.T) {
	f := newAuthFixture()
	f.users.user = activeTestUser()
	f.credentials.credential = &entity.AppUserCredential{
		AppUserGUID:  valueobject.GUID(testUserGUID),
		PasswordHash: "old-hash",
	}
	checker := &fakeCompromisedPasswordChecker{}
	usecase := NewPasswordChangeUsecase(f.uowProvider, f.hasher, checker, f.logger)

	err := usecase.Execute(context.Background(), PasswordChangeRequest{
		UserGUID:        testUserGUID,
		CurrentPassword: "OldPass1!",
		NewPassword:     "NewPass1!",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if f.hasher.hashedPassword != "NewPass1!" {
		t.Errorf("hashed password = %q", f.hasher.hashedPassword)
	}
	if f.credentials.saveCalls != 1 || f.sessions.deleteAllCalls != 1 || f.uow.commitCalls != 1 {
		t.Errorf("save=%d deleteAll=%d commit=%d", f.credentials.saveCalls, f.sessions.deleteAllCalls, f.uow.commitCalls)
	}
	if f.logger.containsArg("alice") {
		t.Error("logs contain plain personal data")
	}
}

func TestPasswordChangeErrors(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*authFixture, *fakeCompromisedPasswordChecker)
		request PasswordChangeRequest
		wantErr error
	}{
		{
			name: "wrong current password",
			setup: func(f *authFixture, _ *fakeCompromisedPasswordChecker) {
				f.hasher.compareErr = errors.New("mismatch")
			},
			request: PasswordChangeRequest{UserGUID: testUserGUID, CurrentPassword: "wrong", NewPassword: "NewPass1!"},
			wantErr: ErrInvalidCurrentPassword,
		},
		{
			name:    "weak new password",
			request: PasswordChangeRequest{UserGUID: testUserGUID, CurrentPassword: "OldPass1!", NewPassword: "weak"},
			wantErr: valueobject.ErrWeakPassword,
		},
		{
			name: "compromised new password",
			setup: func(_ *authFixture, checker *fakeCompromisedPasswordChecker) {
				checker.compromised = true
			},
			request: PasswordChangeRequest{UserGUID: testUserGUID, CurrentPassword: "OldPass1!", NewPassword: "NewPass1!"},
			wantErr: valueobject.ErrCompromisedPassword,
		},
		{
			name: "missing user",
			setup: func(f *authFixture, _ *fakeCompromisedPasswordChecker) {
				f.users.getErr = repository.ErrEntityNotFound
			},
			request: PasswordChangeRequest{UserGUID: testUserGUID, CurrentPassword: "OldPass1!", NewPassword: "NewPass1!"},
			wantErr: ErrSessionInvalid,
		},
		{
			name: "suspended user",
			setup: func(f *authFixture, _ *fakeCompromisedPasswordChecker) {
				f.suspensions.suspension = &entity.AppUserSuspension{}
			},
			request: PasswordChangeRequest{UserGUID: testUserGUID, CurrentPassword: "OldPass1!", NewPassword: "NewPass1!"},
			wantErr: ErrAccountSuspended,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAuthFixture()
			f.users.user = activeTestUser()
			f.credentials.credential = &entity.AppUserCredential{
				AppUserGUID:  valueobject.GUID(testUserGUID),
				PasswordHash: "old-hash",
			}
			checker := &fakeCompromisedPasswordChecker{}
			if tt.setup != nil {
				tt.setup(f, checker)
			}
			usecase := NewPasswordChangeUsecase(f.uowProvider, f.hasher, checker, f.logger)

			err := usecase.Execute(context.Background(), tt.request)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if f.credentials.saveCalls != 0 {
				t.Error("failed password change saved the credential")
			}
		})
	}
}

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

type registrationFinishFixture struct {
	usecase *RegistrationFinishUsecase
	auth    *authFixture
	cache   *fakePendingRegistrationCache
	pending entity.PendingRegistration
}

func newRegistrationFinishFixture(t *testing.T) *registrationFinishFixture {
	t.Helper()

	auth := newAuthFixture()
	pending, err := entity.NewPendingRegistration(
		valueobject.Username("alice"),
		valueobject.Email("alice@example.com"),
		"password-hash",
		10*time.Minute,
	)
	if err != nil {
		t.Fatalf("create pending registration: %v", err)
	}
	cache := &fakePendingRegistrationCache{
		acquired: true,
		stored:   map[string]entity.PendingRegistration{"alice": pending},
	}
	usecase := NewRegistrationFinishUsecase(auth.uowProvider, cache, auth.guids, auth.logger)
	return &registrationFinishFixture{
		usecase: usecase,
		auth:    auth,
		cache:   cache,
		pending: pending,
	}
}

func TestRegistrationFinishSuccess(t *testing.T) {
	f := newRegistrationFinishFixture(t)
	f.auth.credentials.err = repository.ErrEntityNotFound

	response, err := f.usecase.Execute(context.Background(), RegistrationFinishRequest{
		Username:         "alice",
		ConfirmationCode: f.pending.Code.String(),
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if response.Username != "alice" {
		t.Errorf("username = %q, want alice", response.Username)
	}
	if response.GUID != "44444444-4444-4444-4444-444444444444" {
		t.Errorf("guid = %q", response.GUID)
	}
	if f.auth.users.createCalls != 1 || f.auth.credentials.createCalls != 1 {
		t.Errorf("create calls: user=%d credential=%d, want 1 and 1",
			f.auth.users.createCalls, f.auth.credentials.createCalls)
	}
	if f.auth.uow.commitCalls != 1 {
		t.Errorf("commit calls = %d, want 1", f.auth.uow.commitCalls)
	}
	if f.cache.deleteCalls != 1 {
		t.Errorf("cache delete calls = %d, want 1", f.cache.deleteCalls)
	}
	if f.auth.users.user == nil || f.auth.users.user.ActivatedAt == nil {
		t.Error("user was not created as activated")
	}
	if f.auth.credentials.credential == nil {
		t.Fatal("credential was not created")
	}
	if f.auth.credentials.credential.PasswordHash != "password-hash" {
		t.Errorf("password hash = %q", f.auth.credentials.credential.PasswordHash)
	}
	if f.auth.logger.containsArg("alice") || f.auth.logger.containsArg("alice@example.com") {
		t.Error("logs contain plain personal data")
	}
}

func TestRegistrationFinishInvalidCode(t *testing.T) {
	f := newRegistrationFinishFixture(t)
	invalidCode := "000000"
	if f.pending.Code.String() == invalidCode {
		invalidCode = "111111"
	}

	_, err := f.usecase.Execute(context.Background(), RegistrationFinishRequest{
		Username:         "alice",
		ConfirmationCode: invalidCode,
	})
	if !errors.Is(err, ErrRegistrationCodeInvalid) {
		t.Fatalf("error = %v, want ErrRegistrationCodeInvalid", err)
	}
	if f.auth.uowProvider.beginCalls != 0 {
		t.Error("invalid code started a transaction")
	}
	if f.cache.stored["alice"].Attempts != 1 {
		t.Errorf("attempts = %d, want 1", f.cache.stored["alice"].Attempts)
	}
}

func TestRegistrationFinishTooManyAttempts(t *testing.T) {
	f := newRegistrationFinishFixture(t)
	pending := f.pending
	pending.Attempts = maxRegistrationCodeAttempts - 1
	f.cache.stored["alice"] = pending

	requestCode := "000000"
	if f.pending.Code.String() == requestCode {
		requestCode = "111111"
	}

	_, err := f.usecase.Execute(context.Background(), RegistrationFinishRequest{
		Username:         "alice",
		ConfirmationCode: requestCode,
	})
	if !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("error = %v, want ErrTooManyAttempts", err)
	}
	if _, ok := f.cache.stored["alice"]; ok {
		t.Error("pending registration was not removed")
	}
}

func TestRegistrationFinishMissingOrExpiredPending(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*registrationFinishFixture)
	}{
		{
			name: "missing",
			setup: func(f *registrationFinishFixture) {
				f.cache.stored = map[string]entity.PendingRegistration{}
			},
		},
		{
			name: "expired",
			setup: func(f *registrationFinishFixture) {
				pending := f.pending
				pending.CreatedAt = time.Now().Add(-time.Hour)
				pending.ExpireAt = time.Now().Add(-time.Minute)
				f.cache.stored["alice"] = pending
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRegistrationFinishFixture(t)
			tt.setup(f)

			_, err := f.usecase.Execute(context.Background(), RegistrationFinishRequest{
				Username:         "alice",
				ConfirmationCode: f.pending.Code.String(),
			})
			if !errors.Is(err, ErrRegistrationCodeInvalid) {
				t.Fatalf("error = %v, want ErrRegistrationCodeInvalid", err)
			}
		})
	}
}

func TestRegistrationFinishConflicts(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*registrationFinishFixture)
		wantErr error
	}{
		{
			name: "username taken",
			setup: func(f *registrationFinishFixture) {
				f.auth.users.exists = true
			},
			wantErr: ErrUsernameTaken,
		},
		{
			name: "email taken",
			setup: func(f *registrationFinishFixture) {
				f.auth.credentials.credential = &entity.AppUserCredential{}
			},
			wantErr: ErrEmailTaken,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRegistrationFinishFixture(t)
			tt.setup(f)

			_, err := f.usecase.Execute(context.Background(), RegistrationFinishRequest{
				Username:         "alice",
				ConfirmationCode: f.pending.Code.String(),
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if f.auth.users.createCalls != 0 || f.auth.credentials.createCalls != 0 {
				t.Error("conflict created records")
			}
		})
	}
}

func TestRegistrationFinishCommitFailureKeepsPending(t *testing.T) {
	f := newRegistrationFinishFixture(t)
	f.auth.credentials.err = repository.ErrEntityNotFound
	commitErr := errors.New("commit failed")
	f.auth.uow.commitErr = commitErr

	_, err := f.usecase.Execute(context.Background(), RegistrationFinishRequest{
		Username:         "alice",
		ConfirmationCode: f.pending.Code.String(),
	})
	if !errors.Is(err, commitErr) {
		t.Fatalf("error = %v, want wrapped %v", err, commitErr)
	}
	if _, ok := f.cache.stored["alice"]; !ok {
		t.Error("pending registration was deleted after rollback")
	}
	if f.auth.uow.commitCalls != 1 {
		t.Errorf("commit calls = %d, want 1", f.auth.uow.commitCalls)
	}
}

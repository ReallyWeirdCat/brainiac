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
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

const maxRegistrationCodeAttempts = 5

type RegistrationFinishUsecase struct {
	uow          ports.UnitOfWorkProvider
	pendingCache ports.Cache[entity.PendingRegistration]
	guidProvider ports.GuidProvider
	logger       ports.Logger
}

func NewRegistrationFinishUsecase(
	uow ports.UnitOfWorkProvider,
	pendingCache ports.Cache[entity.PendingRegistration],
	guidProvider ports.GuidProvider,
	logger ports.Logger,
) *RegistrationFinishUsecase {
	return &RegistrationFinishUsecase{
		uow:          uow,
		pendingCache: pendingCache,
		guidProvider: guidProvider,
		logger:       logger,
	}
}

func (r *RegistrationFinishUsecase) Execute(ctx context.Context, req RegistrationFinishRequest) (*RegistrationFinishResponse, error) {
	username, err := valueobject.NewUsername(req.Username)
	if err != nil {
		return nil, err
	}
	code, err := valueobject.ConfirmationCodeFromString(req.ConfirmationCode)
	if err != nil {
		return nil, ErrRegistrationCodeInvalid.FromError(err)
	}

	pending, err := r.pendingCache.Get(ctx, username.String())
	if err != nil {
		return nil, fmt.Errorf("get pending registration: %w", err)
	}
	if pending == nil || !pending.IsValid() {
		if pending != nil {
			_ = r.pendingCache.Delete(ctx, username.String())
		}
		return nil, ErrRegistrationCodeInvalid
	}

	if subtle.ConstantTimeCompare([]byte(code.String()), []byte(pending.Code.String())) != 1 {
		return nil, r.recordFailedAttempt(ctx, username.String(), pending)
	}

	uow, err := r.uow.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin registration transaction: %w", err)
	}
	defer uow.Rollback(ctx)

	usernameTaken, err := uow.AppUser().ExistsByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("check username availability: %w", err)
	}
	if usernameTaken {
		return nil, ErrUsernameTaken
	}

	existingCredential, err := uow.AppUserCredential().GetByEmail(ctx, pending.Email)
	if err != nil && !errors.Is(err, repository.ErrEntityNotFound) {
		return nil, fmt.Errorf("find credential by email: %w", err)
	}
	if existingCredential != nil {
		return nil, ErrEmailTaken
	}

	guid, err := r.guidProvider.New()
	if err != nil {
		return nil, fmt.Errorf("generate user guid: %w", err)
	}

	now := time.Now()
	if _, err := uow.AppUser().Create(ctx, &entity.AppUser{
		GUID:        guid,
		Username:    username,
		ActivatedAt: &now,
	}); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	if _, err := uow.AppUserCredential().Create(ctx, &entity.AppUserCredential{
		AppUserGUID:  guid,
		Email:        &pending.Email,
		PasswordHash: pending.PasswordHash,
	}); err != nil {
		return nil, fmt.Errorf("create user credential: %w", err)
	}

	if err := uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit registration: %w", err)
	}
	if err := r.pendingCache.Delete(ctx, username.String()); err != nil {
		r.logger.WithContext(ctx).Warn("failed to delete pending registration after completion", "error", err)
	}
	r.logger.WithContext(ctx).Info("registration completed", "user_guid", guid.String())

	return &RegistrationFinishResponse{
		GUID:     guid.String(),
		Username: username.String(),
	}, nil
}

func (r *RegistrationFinishUsecase) recordFailedAttempt(ctx context.Context, key string, pending *entity.PendingRegistration) error {
	pending.Attempts++
	if pending.Attempts >= maxRegistrationCodeAttempts {
		if err := r.pendingCache.Delete(ctx, key); err != nil {
			return fmt.Errorf("delete pending registration: %w", err)
		}
		return ErrTooManyAttempts
	}

	ttl := time.Until(pending.ExpireAt)
	if ttl <= 0 {
		_ = r.pendingCache.Delete(ctx, key)
		return ErrRegistrationCodeInvalid
	}
	if err := r.pendingCache.Set(ctx, key, *pending, ttl); err != nil {
		return fmt.Errorf("update pending registration: %w", err)
	}
	return ErrRegistrationCodeInvalid
}

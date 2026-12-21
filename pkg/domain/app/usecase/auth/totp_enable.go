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
	"fmt"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

type TOTPEnableUsecase struct {
	uow          ports.UnitOfWorkProvider
	pendingCache ports.Cache[entity.TOTPSecret]
	totp         ports.TOTPProvider
	logger       ports.Logger
}

func NewTOTPEnableUsecase(
	uow ports.UnitOfWorkProvider,
	pendingCache ports.Cache[entity.TOTPSecret],
	totp ports.TOTPProvider,
	logger ports.Logger,
) *TOTPEnableUsecase {
	return &TOTPEnableUsecase{
		uow:          uow,
		pendingCache: pendingCache,
		totp:         totp,
		logger:       logger,
	}
}

func (u *TOTPEnableUsecase) Execute(ctx context.Context, req TOTPEnableRequest) error {
	userGUID, err := valueobject.NewGUID(req.UserGUID)
	if err != nil {
		return ErrSessionInvalid.FromError(err)
	}

	pending, err := u.pendingCache.Get(ctx, userGUID.String())
	if err != nil {
		return fmt.Errorf("get pending TOTP secret: %w", err)
	}
	if pending == nil || pending.AppUserGUID != userGUID {
		return ErrTOTPSetupExpired
	}

	matchedAt, ok, err := u.totp.Validate(pending.SecretBase32, req.TOTPCode)
	if err != nil {
		return fmt.Errorf("validate TOTP code: %w", err)
	}
	if !ok {
		return ErrInvalidTOTPCode
	}

	uow, err := u.uow.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin TOTP enable transaction: %w", err)
	}
	defer uow.Rollback(ctx)

	user, err := uow.AppUser().Get(ctx, userGUID)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return ErrSessionInvalid.FromError(err)
		}
		return fmt.Errorf("get user: %w", err)
	}
	if err := ensureAccountActivated(user); err != nil {
		return err
	}
	if err := ensureNotSuspended(ctx, uow, userGUID); err != nil {
		return err
	}
	if _, err := uow.TOTPSecret().Get(ctx, userGUID); err == nil {
		return ErrTOTPAlreadyEnabled
	} else if !errors.Is(err, repository.ErrEntityNotFound) {
		return fmt.Errorf("check TOTP secret: %w", err)
	}

	secret := &entity.TOTPSecret{
		AppUserGUID:  userGUID,
		SecretBase32: pending.SecretBase32,
		LastUsedAt:   &matchedAt,
		CreatedAt:    time.Now(),
	}
	if _, err := uow.TOTPSecret().Create(ctx, secret); err != nil {
		return fmt.Errorf("create TOTP secret: %w", err)
	}
	if err := uow.Commit(ctx); err != nil {
		return fmt.Errorf("commit TOTP enable: %w", err)
	}
	if err := u.pendingCache.Delete(ctx, userGUID.String()); err != nil {
		u.logger.WithContext(ctx).Warn("failed to delete pending TOTP secret after enable", "error", err)
	}
	u.logger.WithContext(ctx).Info("TOTP enabled", "user_guid", userGUID.String())
	return nil
}

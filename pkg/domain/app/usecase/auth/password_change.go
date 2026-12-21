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

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

type PasswordChangeUsecase struct {
	uow        ports.UnitOfWorkProvider
	hasher     ports.PasswordHasher
	pwdChecker ports.CompromisedPasswordChecker
	logger     ports.Logger
}

func NewPasswordChangeUsecase(
	uow ports.UnitOfWorkProvider,
	hasher ports.PasswordHasher,
	pwdChecker ports.CompromisedPasswordChecker,
	logger ports.Logger,
) *PasswordChangeUsecase {
	return &PasswordChangeUsecase{
		uow:        uow,
		hasher:     hasher,
		pwdChecker: pwdChecker,
		logger:     logger,
	}
}

func (u *PasswordChangeUsecase) Execute(ctx context.Context, req PasswordChangeRequest) error {
	userGUID, err := valueobject.NewGUID(req.UserGUID)
	if err != nil {
		return ErrSessionInvalid.FromError(err)
	}
	if req.CurrentPassword == "" {
		return ErrInvalidCurrentPassword
	}
	password, err := valueobject.NewPassword(req.NewPassword)
	if err != nil {
		return err
	}
	compromised, err := u.pwdChecker.IsCompromised(string(password))
	if err != nil {
		return fmt.Errorf("check compromised password: %w", err)
	}
	if compromised {
		return valueobject.ErrCompromisedPassword
	}

	uow, err := u.uow.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin password change transaction: %w", err)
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

	credential, err := uow.AppUserCredential().Get(ctx, userGUID)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return ErrSessionInvalid.FromError(err)
		}
		return fmt.Errorf("get user credential: %w", err)
	}
	if err := u.hasher.Compare(credential.PasswordHash, req.CurrentPassword); err != nil {
		return ErrInvalidCurrentPassword
	}

	passwordHash, err := u.hasher.Hash(string(password))
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	credential.PasswordHash = passwordHash
	if _, err := uow.AppUserCredential().Save(ctx, credential); err != nil {
		return fmt.Errorf("save user credential: %w", err)
	}
	if err := uow.AppUserSession().DeleteAllByAppUserGUID(ctx, userGUID); err != nil {
		return fmt.Errorf("invalidate sessions: %w", err)
	}

	if err := uow.Commit(ctx); err != nil {
		return fmt.Errorf("commit password change: %w", err)
	}
	u.logger.WithContext(ctx).Info("password changed", "user_guid", userGUID.String())
	return nil
}

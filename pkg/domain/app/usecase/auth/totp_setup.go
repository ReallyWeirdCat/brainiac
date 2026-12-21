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

const (
	totpIssuer   = "Brainiac"
	totpSetupTTL = 10 * time.Minute
)

type TOTPSetupUsecase struct {
	uow          ports.UnitOfWorkProvider
	pendingCache ports.Cache[entity.TOTPSecret]
	totp         ports.TOTPProvider
}

func NewTOTPSetupUsecase(
	uow ports.UnitOfWorkProvider,
	pendingCache ports.Cache[entity.TOTPSecret],
	totp ports.TOTPProvider,
) *TOTPSetupUsecase {
	return &TOTPSetupUsecase{
		uow:          uow,
		pendingCache: pendingCache,
		totp:         totp,
	}
}

func (u *TOTPSetupUsecase) Execute(ctx context.Context, req TOTPSetupRequest) (*TOTPSetupResponse, error) {
	userGUID, err := valueobject.NewGUID(req.UserGUID)
	if err != nil {
		return nil, ErrSessionInvalid.FromError(err)
	}

	uow, err := u.uow.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create unit of work: %w", err)
	}
	user, err := uow.AppUser().Get(ctx, userGUID)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return nil, ErrSessionInvalid.FromError(err)
		}
		return nil, fmt.Errorf("get user: %w", err)
	}
	if err := ensureAccountActivated(user); err != nil {
		return nil, err
	}
	if err := ensureNotSuspended(ctx, uow, userGUID); err != nil {
		return nil, err
	}

	_, err = uow.TOTPSecret().Get(ctx, userGUID)
	if err == nil {
		return nil, ErrTOTPAlreadyEnabled
	}
	if !errors.Is(err, repository.ErrEntityNotFound) {
		return nil, fmt.Errorf("check TOTP secret: %w", err)
	}

	secret, err := u.totp.GenerateSecret()
	if err != nil {
		return nil, fmt.Errorf("generate TOTP secret: %w", err)
	}

	pending := entity.TOTPSecret{
		AppUserGUID:  userGUID,
		SecretBase32: secret,
		CreatedAt:    time.Now(),
	}
	if !pending.IsValid() {
		return nil, fmt.Errorf("generated TOTP secret is invalid")
	}
	if err := u.pendingCache.Set(ctx, userGUID.String(), pending, totpSetupTTL); err != nil {
		return nil, fmt.Errorf("store pending TOTP secret: %w", err)
	}

	return &TOTPSetupResponse{
		Secret:          secret,
		ProvisioningURI: u.totp.ProvisioningURI(totpIssuer, user.Username.String(), secret),
	}, nil
}

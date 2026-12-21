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
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

type ConfirmTOTPUsecase struct {
	uow          ports.UnitOfWorkProvider
	guidProvider ports.GuidProvider
	tokens       ports.TokenProvider
	totp         ports.TOTPProvider
	refreshTTL   time.Duration
}

func NewConfirmTOTPUsecase(
	uow ports.UnitOfWorkProvider,
	guidProvider ports.GuidProvider,
	tokens ports.TokenProvider,
	totp ports.TOTPProvider,
	config config.AppConfigProvider,
) *ConfirmTOTPUsecase {
	return &ConfirmTOTPUsecase{
		uow:          uow,
		guidProvider: guidProvider,
		tokens:       tokens,
		totp:         totp,
		refreshTTL:   config.Get().Security.JWT.RefreshTokenTTL,
	}
}

func (u *ConfirmTOTPUsecase) Execute(ctx context.Context, req ConfirmTOTPRequest) (*ConfirmTOTPResponse, error) {
	claims, err := u.tokens.ValidateTOTPToken(req.TempTOTPToken)
	if err != nil || claims == nil {
		return nil, ErrInvalidTOTPToken.FromError(err)
	}
	if claims.UserGUID == "" {
		return nil, ErrInvalidTOTPToken
	}

	userGUID, err := valueobject.NewGUID(claims.UserGUID)
	if err != nil {
		return nil, ErrInvalidTOTPToken.FromError(err)
	}

	uow, err := u.uow.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin TOTP confirmation transaction: %w", err)
	}
	defer uow.Rollback(ctx)

	user, err := uow.AppUser().Get(ctx, userGUID)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return nil, ErrInvalidTOTPToken.FromError(err)
		}
		return nil, fmt.Errorf("get user: %w", err)
	}
	if err := ensureAccountActivated(user); err != nil {
		return nil, err
	}
	if err := ensureNotSuspended(ctx, uow, userGUID); err != nil {
		return nil, err
	}

	secret, err := uow.TOTPSecret().Get(ctx, userGUID)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return nil, ErrInvalidTOTPCode.FromError(err)
		}
		return nil, fmt.Errorf("get TOTP secret: %w", err)
	}

	matchedAt, ok, err := u.totp.Validate(secret.SecretBase32, req.TOTPCode)
	if err != nil {
		return nil, fmt.Errorf("validate TOTP code: %w", err)
	}
	if !ok {
		return nil, ErrInvalidTOTPCode
	}
	if secret.LastUsedAt != nil && !matchedAt.After(*secret.LastUsedAt) {
		return nil, ErrInvalidTOTPCode
	}

	secret.LastUsedAt = &matchedAt
	if _, err := uow.TOTPSecret().Update(ctx, secret); err != nil {
		return nil, fmt.Errorf("update TOTP secret: %w", err)
	}

	_, accessToken, refreshToken, err := createSessionAndTokens(
		ctx,
		uow,
		u.guidProvider,
		u.tokens,
		u.refreshTTL,
		user,
		req.ClientIP,
		req.UserAgent,
	)
	if err != nil {
		return nil, err
	}

	if err := uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit TOTP confirmation: %w", err)
	}

	return &ConfirmTOTPResponse{
		GUID:         user.GUID.String(),
		Username:     user.Username.String(),
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil
}

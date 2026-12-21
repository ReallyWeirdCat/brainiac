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

const dummyPasswordHash = "$2a$10$UclA.gfpBcC7iHYdmlOdQeCgS/ayoyoBekr4C7JTWAXGuWb.pwHFG"

type LoginUsecase struct {
	uow           ports.UnitOfWorkProvider
	hasher        ports.PasswordHasher
	guidProvider  ports.GuidProvider
	tokenProvider ports.TokenProvider
	refreshTTL    time.Duration
	delay         func(context.Context)
}

func NewLoginUsecase(
	uow ports.UnitOfWorkProvider,
	hasher ports.PasswordHasher,
	guidProvider ports.GuidProvider,
	tokenProvider ports.TokenProvider,
	config config.AppConfigProvider,
) *LoginUsecase {
	return &LoginUsecase{
		uow:           uow,
		hasher:        hasher,
		guidProvider:  guidProvider,
		tokenProvider: tokenProvider,
		refreshTTL:    config.Get().Security.JWT.RefreshTokenTTL,
		delay:         randomDelay,
	}
}

func (u *LoginUsecase) Execute(ctx context.Context, req LoginRequest) (*LoginResponse, error) {
	u.delay(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	username, err := valueobject.NewUsername(req.Username)
	if err != nil || req.Password == "" {
		return nil, ErrInvalidCredentials
	}

	uow, err := u.uow.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin login transaction: %w", err)
	}
	defer uow.Rollback(ctx)

	user, err := uow.AppUser().GetByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			// Equalize the cost of an unknown user with a real bcrypt compare.
			_ = u.hasher.Compare(dummyPasswordHash, req.Password)
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("get user by username: %w", err)
	}

	credential, err := uow.AppUserCredential().Get(ctx, user.GUID)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			_ = u.hasher.Compare(dummyPasswordHash, req.Password)
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("get user credential: %w", err)
	}
	if err := u.hasher.Compare(credential.PasswordHash, req.Password); err != nil {
		return nil, ErrInvalidCredentials
	}

	if err := ensureAccountActivated(user); err != nil {
		return nil, err
	}
	if err := ensureNotSuspended(ctx, uow, user.GUID); err != nil {
		return nil, err
	}

	_, err = uow.TOTPSecret().Get(ctx, user.GUID)
	if err == nil {
		tempToken, tokenErr := u.tokenProvider.IssueTOTPToken(user.GUID.String())
		if tokenErr != nil {
			return nil, fmt.Errorf("issue TOTP token: %w", tokenErr)
		}
		return &LoginResponse{
			GUID:          user.GUID.String(),
			Username:      user.Username.String(),
			TempTOTPToken: tempToken,
			TOTPRequired:  true,
		}, nil
	}
	if !errors.Is(err, repository.ErrEntityNotFound) {
		return nil, fmt.Errorf("get TOTP secret: %w", err)
	}

	_, accessToken, refreshToken, err := createSessionAndTokens(
		ctx,
		uow,
		u.guidProvider,
		u.tokenProvider,
		u.refreshTTL,
		user,
		req.ClientIP,
		req.UserAgent,
	)
	if err != nil {
		return nil, err
	}

	if err := uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit login: %w", err)
	}

	return &LoginResponse{
		GUID:         user.GUID.String(),
		Username:     user.Username.String(),
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil
}

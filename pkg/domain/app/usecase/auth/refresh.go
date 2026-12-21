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
	"fmt"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
)

type RefreshSessionUsecase struct {
	uow    ports.UnitOfWorkProvider
	tokens ports.TokenProvider
}

func NewRefreshSessionUsecase(uow ports.UnitOfWorkProvider, tokens ports.TokenProvider) *RefreshSessionUsecase {
	return &RefreshSessionUsecase{
		uow:    uow,
		tokens: tokens,
	}
}

func (u *RefreshSessionUsecase) Execute(ctx context.Context, req RefreshRequest) (*RefreshResponse, error) {
	claims, err := u.tokens.ValidateRefreshToken(req.RefreshToken)
	if err != nil {
		return nil, ErrSessionInvalid.FromError(err)
	}

	uow, err := u.uow.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin refresh transaction: %w", err)
	}
	defer uow.Rollback(ctx)

	session, user, err := loadSessionForClaims(ctx, uow, claims)
	if err != nil {
		return nil, err
	}

	accessToken, err := u.tokens.IssueAccessToken(user.GUID.String(), session.GUID.String())
	if err != nil {
		return nil, fmt.Errorf("issue access token: %w", err)
	}

	session.LastSeenAt = time.Now()
	if _, err := uow.AppUserSession().Save(ctx, session); err != nil {
		return nil, fmt.Errorf("update session: %w", err)
	}
	if err := uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit refresh: %w", err)
	}

	return &RefreshResponse{AccessToken: accessToken}, nil
}

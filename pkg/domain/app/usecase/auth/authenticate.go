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

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
)

type AuthenticateUsecase struct {
	uow    ports.UnitOfWorkProvider
	tokens ports.TokenProvider
}

func NewAuthenticateUsecase(uow ports.UnitOfWorkProvider, tokens ports.TokenProvider) *AuthenticateUsecase {
	return &AuthenticateUsecase{
		uow:    uow,
		tokens: tokens,
	}
}

func (u *AuthenticateUsecase) Execute(ctx context.Context, req AuthenticateRequest) (*SessionPrincipal, error) {
	claims, err := u.tokens.ValidateAccessToken(req.AccessToken)
	if err != nil {
		return nil, ErrSessionInvalid.FromError(err)
	}

	uow, err := u.uow.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create unit of work: %w", err)
	}
	session, user, err := loadSessionForClaims(ctx, uow, claims)
	if err != nil {
		return nil, err
	}

	return &SessionPrincipal{
		UserGUID:    user.GUID.String(),
		SessionGUID: session.GUID.String(),
		Username:    user.Username.String(),
	}, nil
}

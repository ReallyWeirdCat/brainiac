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
	"net"
	"strings"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

const maxUserAgentLength = 255

func ensureAccountActivated(user *entity.AppUser) error {
	if user.ActivatedAt == nil {
		return ErrAccountNotActivated
	}
	return nil
}

func ensureNotSuspended(ctx context.Context, uow ports.UnitOfWork, userGUID valueobject.GUID) error {
	_, err := uow.AppUserSuspension().GetActiveByAppUserGUID(ctx, userGUID)
	if err == nil {
		return ErrAccountSuspended
	}
	if errors.Is(err, repository.ErrEntityNotFound) {
		return nil
	}
	return fmt.Errorf("check user suspension: %w", err)
}

func createSessionAndTokens(
	ctx context.Context,
	uow ports.UnitOfWork,
	guidProvider ports.GuidProvider,
	tokenProvider ports.TokenProvider,
	refreshTTL time.Duration,
	user *entity.AppUser,
	clientIP string,
	userAgent string,
) (*entity.AppUserSession, string, string, error) {
	sessionGUID, err := guidProvider.New()
	if err != nil {
		return nil, "", "", fmt.Errorf("generate session guid: %w", err)
	}

	now := time.Now()
	expireAt := now.Add(refreshTTL)
	ipv4, ipv6 := normalizeClientIP(clientIP)
	session := &entity.AppUserSession{
		GUID:        sessionGUID,
		AppUserGUID: user.GUID,
		LastIPV4:    ipv4,
		LastIPV6:    ipv6,
		LastAgent:   normalizeUserAgent(userAgent),
		LastSeenAt:  now,
		ExpireAt:    &expireAt,
	}

	created, err := uow.AppUserSession().Create(ctx, session)
	if err != nil {
		return nil, "", "", fmt.Errorf("create session: %w", err)
	}

	accessToken, err := tokenProvider.IssueAccessToken(user.GUID.String(), sessionGUID.String())
	if err != nil {
		return nil, "", "", fmt.Errorf("issue access token: %w", err)
	}
	refreshToken, err := tokenProvider.IssueRefreshToken(user.GUID.String(), sessionGUID.String())
	if err != nil {
		return nil, "", "", fmt.Errorf("issue refresh token: %w", err)
	}

	return created, accessToken, refreshToken, nil
}

func loadSessionForClaims(ctx context.Context, uow ports.UnitOfWork, claims *ports.TokenClaims) (*entity.AppUserSession, *entity.AppUser, error) {
	if claims == nil || claims.SessionGUID == "" {
		return nil, nil, ErrSessionInvalid
	}

	sessionGUID, err := valueobject.NewGUID(claims.SessionGUID)
	if err != nil {
		return nil, nil, ErrSessionInvalid.FromError(err)
	}
	userGUID, err := valueobject.NewGUID(claims.UserGUID)
	if err != nil {
		return nil, nil, ErrSessionInvalid.FromError(err)
	}

	session, err := uow.AppUserSession().Get(ctx, sessionGUID)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return nil, nil, ErrSessionInvalid.FromError(err)
		}
		return nil, nil, fmt.Errorf("get session: %w", err)
	}
	if session.AppUserGUID != userGUID {
		return nil, nil, ErrSessionInvalid
	}
	if session.ExpireAt != nil && !time.Now().Before(*session.ExpireAt) {
		return nil, nil, ErrSessionInvalid
	}

	user, err := uow.AppUser().Get(ctx, userGUID)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return nil, nil, ErrSessionInvalid.FromError(err)
		}
		return nil, nil, fmt.Errorf("get user: %w", err)
	}
	if err := ensureAccountActivated(user); err != nil {
		return nil, nil, ErrSessionInvalid.FromError(err)
	}
	if err := ensureNotSuspended(ctx, uow, userGUID); err != nil {
		return nil, nil, err
	}

	return session, user, nil
}

func normalizeClientIP(raw string) (*string, *string) {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return nil, nil
	}
	if ipv4 := ip.To4(); ipv4 != nil {
		value := ipv4.String()
		return &value, nil
	}
	value := ip.String()
	return nil, &value
}

func normalizeUserAgent(raw string) *string {
	agent := strings.TrimSpace(raw)
	if agent == "" {
		return nil
	}
	if runes := []rune(agent); len(runes) > maxUserAgentLength {
		agent = string(runes[:maxUserAgentLength])
	}
	return &agent
}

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

package transport

import (
	"context"
	"net"
	"net/http"
	"strings"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	usecaseauth "github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/auth"
)

var errSessionRequired = &clientError{
	status:  http.StatusUnauthorized,
	code:    "unauthorized",
	message: "authentication is required",
}

type sessionContextKey struct{}

func sessionFromContext(ctx context.Context) (*usecaseauth.SessionPrincipal, bool) {
	principal, ok := ctx.Value(sessionContextKey{}).(*usecaseauth.SessionPrincipal)
	return principal, ok && principal != nil
}

func requireSession(authenticator SessionAuthenticator, logger ports.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, err := bearerToken(r)
			if err != nil {
				writeError(w, logger, err)
				return
			}

			principal, err := authenticator.Execute(r.Context(), usecaseauth.AuthenticateRequest{
				AccessToken: token,
			})
			if err != nil {
				writeError(w, logger, err)
				return
			}

			ctx := context.WithValue(r.Context(), sessionContextKey{}, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(r *http.Request) (string, error) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", errSessionRequired
	}
	return parts[1], nil
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

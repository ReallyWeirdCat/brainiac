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
	"net/http"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
)

// NewRouter assembles all HTTP routes. The JSON API lives under /api/ and is
// wrapped with the API middleware chain; health and the SPA stay outside it.
func NewRouter(logger ports.Logger, auth *AuthHandler) http.Handler {
	apiMux := http.NewServeMux()
	apiMux.Handle("POST /api/v1/auth/registration/begin", http.HandlerFunc(auth.handleRegistrationBegin))
	apiMux.Handle("POST /api/v1/auth/registration/finish", http.HandlerFunc(auth.handleRegistrationFinish))
	apiMux.Handle("POST /api/v1/auth/login", http.HandlerFunc(auth.handleLogin))
	apiMux.Handle("POST /api/v1/auth/totp/confirm", http.HandlerFunc(auth.handleConfirmTOTP))
	apiMux.Handle("POST /api/v1/auth/refresh", http.HandlerFunc(auth.handleRefresh))
	apiMux.Handle("POST /api/v1/auth/password/reset/begin", http.HandlerFunc(auth.handlePasswordResetBegin))
	apiMux.Handle("POST /api/v1/auth/password/reset/finish", http.HandlerFunc(auth.handlePasswordResetFinish))

	authenticate := requireSession(auth.deps.Authenticator, logger)
	apiMux.Handle("POST /api/v1/auth/logout", authenticate(http.HandlerFunc(auth.handleLogout)))
	apiMux.Handle("GET /api/v1/auth/session", authenticate(http.HandlerFunc(auth.handleSession)))
	apiMux.Handle("POST /api/v1/auth/totp/setup", authenticate(http.HandlerFunc(auth.handleTOTPSetup)))
	apiMux.Handle("POST /api/v1/auth/totp/enable", authenticate(http.HandlerFunc(auth.handleTOTPEnable)))
	apiMux.Handle("POST /api/v1/auth/password/change", authenticate(http.HandlerFunc(auth.handlePasswordChange)))

	api := chain(apiMux,
		requestIDMiddleware,
		loggingMiddleware(logger),
		recoveryMiddleware(logger),
		jsonErrorsMiddleware(logger),
	)

	mux := http.NewServeMux()
	mux.Handle("GET /health", healthHandler())
	mux.Handle("/api/", api)
	mux.Handle("/", spaHandler())
	return mux
}

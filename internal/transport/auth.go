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
	"net/http"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	usecaseauth "github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/auth"
)

// RegistrationBeginUsecase is the input port the HTTP transport needs for
// the registration begin flow.
type RegistrationBeginUsecase interface {
	Execute(ctx context.Context, req usecaseauth.RegistrationBeginRequest) (*usecaseauth.RegistrationBeginResponse, error)
}

type AuthHandler struct {
	logger            ports.Logger
	registrationBegin RegistrationBeginUsecase
}

func NewAuthHandler(logger ports.Logger, registrationBegin RegistrationBeginUsecase) *AuthHandler {
	return &AuthHandler{
		logger:            logger,
		registrationBegin: registrationBegin,
	}
}

type registrationBeginRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type registrationBeginResponse struct {
	Username string `json:"username"`
}

func (h *AuthHandler) handleRegistrationBegin(w http.ResponseWriter, r *http.Request) {
	var req registrationBeginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	resp, err := h.registrationBegin.Execute(r.Context(), usecaseauth.RegistrationBeginRequest{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := writeJSON(w, http.StatusOK, registrationBeginResponse{Username: resp.Username}); err != nil {
		h.logger.Error("failed to write registration response", "error", err)
	}
}

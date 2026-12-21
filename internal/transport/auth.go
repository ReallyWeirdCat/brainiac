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
	"go.uber.org/fx"
)

type RegistrationBeginUsecase interface {
	Execute(ctx context.Context, req usecaseauth.RegistrationBeginRequest) (*usecaseauth.RegistrationBeginResponse, error)
}

type RegistrationFinishUsecase interface {
	Execute(ctx context.Context, req usecaseauth.RegistrationFinishRequest) (*usecaseauth.RegistrationFinishResponse, error)
}

type LoginUsecase interface {
	Execute(ctx context.Context, req usecaseauth.LoginRequest) (*usecaseauth.LoginResponse, error)
}

type ConfirmTOTPUsecase interface {
	Execute(ctx context.Context, req usecaseauth.ConfirmTOTPRequest) (*usecaseauth.ConfirmTOTPResponse, error)
}

type RefreshSessionUsecase interface {
	Execute(ctx context.Context, req usecaseauth.RefreshRequest) (*usecaseauth.RefreshResponse, error)
}

type LogoutUsecase interface {
	Execute(ctx context.Context, sessionGUID string) error
}

type SessionAuthenticator interface {
	Execute(ctx context.Context, req usecaseauth.AuthenticateRequest) (*usecaseauth.SessionPrincipal, error)
}

type TOTPSetupUsecase interface {
	Execute(ctx context.Context, req usecaseauth.TOTPSetupRequest) (*usecaseauth.TOTPSetupResponse, error)
}

type TOTPEnableUsecase interface {
	Execute(ctx context.Context, req usecaseauth.TOTPEnableRequest) error
}

type PasswordResetBeginUsecase interface {
	Execute(ctx context.Context, req usecaseauth.PasswordResetBeginRequest) (*usecaseauth.PasswordResetBeginResponse, error)
}

type PasswordResetFinishUsecase interface {
	Execute(ctx context.Context, req usecaseauth.PasswordResetFinishRequest) error
}

type PasswordChangeUsecase interface {
	Execute(ctx context.Context, req usecaseauth.PasswordChangeRequest) error
}

type AuthHandlerDeps struct {
	fx.In

	RegistrationBegin   RegistrationBeginUsecase
	RegistrationFinish  RegistrationFinishUsecase
	Login               LoginUsecase
	ConfirmTOTP         ConfirmTOTPUsecase
	RefreshSession      RefreshSessionUsecase
	Logout              LogoutUsecase
	Authenticator       SessionAuthenticator
	TOTPSetup           TOTPSetupUsecase
	TOTPEnable          TOTPEnableUsecase
	PasswordResetBegin  PasswordResetBeginUsecase
	PasswordResetFinish PasswordResetFinishUsecase
	PasswordChange      PasswordChangeUsecase
}

type AuthHandler struct {
	logger ports.Logger
	deps   AuthHandlerDeps
}

func NewAuthHandler(logger ports.Logger, deps AuthHandlerDeps) *AuthHandler {
	return &AuthHandler{
		logger: logger,
		deps:   deps,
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

type registrationFinishRequest struct {
	Username         string `json:"username"`
	ConfirmationCode string `json:"confirmation_code"`
}

type registrationFinishResponse struct {
	GUID     string `json:"guid"`
	Username string `json:"username"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	GUID          string `json:"guid,omitempty"`
	Username      string `json:"username,omitempty"`
	AccessToken   string `json:"access_token,omitempty"`
	RefreshToken  string `json:"refresh_token,omitempty"`
	TempTOTPToken string `json:"temp_totp_token,omitempty"`
	TOTPRequired  bool   `json:"totp_required"`
}

type confirmTOTPRequest struct {
	TempTOTPToken string `json:"temp_totp_token"`
	TOTPCode      string `json:"totp_code"`
}

type confirmTOTPResponse struct {
	GUID         string `json:"guid"`
	Username     string `json:"username"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type refreshResponse struct {
	AccessToken string `json:"access_token"`
}

type sessionResponse struct {
	UserGUID    string `json:"user_guid"`
	SessionGUID string `json:"session_guid"`
	Username    string `json:"username"`
}

type totpSetupResponse struct {
	Secret          string `json:"secret"`
	ProvisioningURI string `json:"provisioning_uri"`
}

type totpEnableRequest struct {
	TOTPCode string `json:"totp_code"`
}

type passwordResetBeginRequest struct {
	Email string `json:"email"`
}

type passwordResetFinishRequest struct {
	Email            string `json:"email"`
	ConfirmationCode string `json:"confirmation_code"`
	NewPassword      string `json:"new_password"`
}

type passwordChangeRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *AuthHandler) handleRegistrationBegin(w http.ResponseWriter, r *http.Request) {
	var req registrationBeginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	resp, err := h.deps.RegistrationBegin.Execute(r.Context(), usecaseauth.RegistrationBeginRequest{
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

func (h *AuthHandler) handleRegistrationFinish(w http.ResponseWriter, r *http.Request) {
	var req registrationFinishRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	resp, err := h.deps.RegistrationFinish.Execute(r.Context(), usecaseauth.RegistrationFinishRequest{
		Username:         req.Username,
		ConfirmationCode: req.ConfirmationCode,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := writeJSON(w, http.StatusCreated, registrationFinishResponse{
		GUID:     resp.GUID,
		Username: resp.Username,
	}); err != nil {
		h.logger.Error("failed to write registration finish response", "error", err)
	}
}

func (h *AuthHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	resp, err := h.deps.Login.Execute(r.Context(), usecaseauth.LoginRequest{
		Username:  req.Username,
		Password:  req.Password,
		ClientIP:  clientIP(r),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := writeJSON(w, http.StatusOK, loginResponse{
		GUID:          resp.GUID,
		Username:      resp.Username,
		AccessToken:   resp.AccessToken,
		RefreshToken:  resp.RefreshToken,
		TempTOTPToken: resp.TempTOTPToken,
		TOTPRequired:  resp.TOTPRequired,
	}); err != nil {
		h.logger.Error("failed to write login response", "error", err)
	}
}

func (h *AuthHandler) handleConfirmTOTP(w http.ResponseWriter, r *http.Request) {
	var req confirmTOTPRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	resp, err := h.deps.ConfirmTOTP.Execute(r.Context(), usecaseauth.ConfirmTOTPRequest{
		TempTOTPToken: req.TempTOTPToken,
		TOTPCode:      req.TOTPCode,
		ClientIP:      clientIP(r),
		UserAgent:     r.UserAgent(),
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := writeJSON(w, http.StatusOK, confirmTOTPResponse{
		GUID:         resp.GUID,
		Username:     resp.Username,
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
	}); err != nil {
		h.logger.Error("failed to write TOTP confirmation response", "error", err)
	}
}

func (h *AuthHandler) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	resp, err := h.deps.RefreshSession.Execute(r.Context(), usecaseauth.RefreshRequest{
		RefreshToken: req.RefreshToken,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := writeJSON(w, http.StatusOK, refreshResponse{AccessToken: resp.AccessToken}); err != nil {
		h.logger.Error("failed to write refresh response", "error", err)
	}
}

func (h *AuthHandler) handleLogout(w http.ResponseWriter, r *http.Request) {
	principal, ok := sessionFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, errSessionRequired)
		return
	}
	if err := h.deps.Logout.Execute(r.Context(), principal.SessionGUID); err != nil {
		writeError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) handleSession(w http.ResponseWriter, r *http.Request) {
	principal, ok := sessionFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, errSessionRequired)
		return
	}
	if err := writeJSON(w, http.StatusOK, sessionResponse{
		UserGUID:    principal.UserGUID,
		SessionGUID: principal.SessionGUID,
		Username:    principal.Username,
	}); err != nil {
		h.logger.Error("failed to write session response", "error", err)
	}
}

func (h *AuthHandler) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	principal, ok := sessionFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, errSessionRequired)
		return
	}

	resp, err := h.deps.TOTPSetup.Execute(r.Context(), usecaseauth.TOTPSetupRequest{
		UserGUID: principal.UserGUID,
	})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := writeJSON(w, http.StatusOK, totpSetupResponse{
		Secret:          resp.Secret,
		ProvisioningURI: resp.ProvisioningURI,
	}); err != nil {
		h.logger.Error("failed to write TOTP setup response", "error", err)
	}
}

func (h *AuthHandler) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	principal, ok := sessionFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, errSessionRequired)
		return
	}

	var req totpEnableRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := h.deps.TOTPEnable.Execute(r.Context(), usecaseauth.TOTPEnableRequest{
		UserGUID: principal.UserGUID,
		TOTPCode: req.TOTPCode,
	}); err != nil {
		writeError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) handlePasswordResetBegin(w http.ResponseWriter, r *http.Request) {
	var req passwordResetBeginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	if _, err := h.deps.PasswordResetBegin.Execute(r.Context(), usecaseauth.PasswordResetBeginRequest{
		Email: req.Email,
	}); err != nil {
		writeError(w, h.logger, err)
		return
	}
	if err := writeJSON(w, http.StatusOK, struct{}{}); err != nil {
		h.logger.Error("failed to write password reset begin response", "error", err)
	}
}

func (h *AuthHandler) handlePasswordResetFinish(w http.ResponseWriter, r *http.Request) {
	var req passwordResetFinishRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := h.deps.PasswordResetFinish.Execute(r.Context(), usecaseauth.PasswordResetFinishRequest{
		Email:            req.Email,
		ConfirmationCode: req.ConfirmationCode,
		NewPassword:      req.NewPassword,
	}); err != nil {
		writeError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) handlePasswordChange(w http.ResponseWriter, r *http.Request) {
	principal, ok := sessionFromContext(r.Context())
	if !ok {
		writeError(w, h.logger, errSessionRequired)
		return
	}

	var req passwordChangeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}

	if err := h.deps.PasswordChange.Execute(r.Context(), usecaseauth.PasswordChangeRequest{
		UserGUID:        principal.UserGUID,
		CurrentPassword: req.CurrentPassword,
		NewPassword:     req.NewPassword,
	}); err != nil {
		writeError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

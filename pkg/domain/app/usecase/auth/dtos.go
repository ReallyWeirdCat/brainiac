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

// RegisterRequest contains the data needed to register a new user.
type RegistrationBeginRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// RegisterResponse returns the created user's identifier and basic info.
type RegistrationBeginResponse struct {
	Username string `json:"username"`
}

type RegistrationFinishRequest struct {
	Username         string `json:"username"`
	ConfirmationCode string `json:"confirmation_code"`
}

type RegistrationFinishResponse struct {
	GUID     string `json:"guid"`
	Username string `json:"username"`
}

// LoginRequest contains credentials for logging in.
type LoginRequest struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	ClientIP  string `json:"-"`
	UserAgent string `json:"-"`
}

// LoginResponse returns user's info and a session token on success login attempt.
// If TOTP is enabled, a temporary token for TOTP confirmation is returned instead.
type LoginResponse struct {
	GUID          string `json:"guid,omitempty"`
	Username      string `json:"username,omitempty"`
	AccessToken   string `json:"access_token,omitempty"`
	RefreshToken  string `json:"refresh_token,omitempty"`
	TempTOTPToken string `json:"temp_totp_token,omitempty"`
	TOTPRequired  bool   `json:"totp_required"`
}

// ConfirmTOTPRequest is a struct for requesting TOTP confirmation.
type ConfirmTOTPRequest struct {
	TempTOTPToken string `json:"temp_totp_token"`
	TOTPCode      string `json:"totp_code"`
	ClientIP      string `json:"-"`
	UserAgent     string `json:"-"`
}

// ConfirmTOTPResponse is a struct representing the response to confirming TOTP.
type ConfirmTOTPResponse struct {
	GUID         string `json:"guid"`
	Username     string `json:"username"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type TOTPSetupRequest struct {
	UserGUID string `json:"-"`
}

type TOTPSetupResponse struct {
	Secret          string `json:"secret"`
	ProvisioningURI string `json:"provisioning_uri"`
}

type TOTPEnableRequest struct {
	UserGUID string `json:"-"`
	TOTPCode string `json:"totp_code"`
}

type PasswordResetBeginRequest struct {
	Email string `json:"email"`
}

type PasswordResetBeginResponse struct{}

type PasswordResetFinishRequest struct {
	Email            string `json:"email"`
	ConfirmationCode string `json:"confirmation_code"`
	NewPassword      string `json:"new_password"`
}

type PasswordChangeRequest struct {
	UserGUID        string `json:"-"`
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type RefreshResponse struct {
	AccessToken string `json:"access_token"`
}

type AuthenticateRequest struct {
	AccessToken string `json:"-"`
}

type SessionPrincipal struct {
	UserGUID    string `json:"user_guid"`
	SessionGUID string `json:"session_guid"`
	Username    string `json:"username"`
}

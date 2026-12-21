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

import domerr "github.com/ReallyWeirdCat/brainiac/pkg/domain/errors"

var (
	ErrRegistrationDisabled     = domerr.NewDomainError("registration is disabled", nil).WithType(domerr.Forbidden)
	ErrCodeAlreadySent          = domerr.NewDomainError("code has already been sent", nil).WithType(domerr.LimitExceeded)
	ErrEmailRequired            = domerr.NewDomainError("provider requires email for registration", nil).WithType(domerr.Validation)
	ErrUsernameTaken            = domerr.NewDomainError("username taken", nil).WithType(domerr.Conflict)
	ErrEmailTaken               = domerr.NewDomainError("email already registered", nil).WithType(domerr.Conflict)
	ErrRegistrationCodeInvalid  = domerr.NewDomainError("invalid or expired registration code", nil).WithType(domerr.Validation)
	ErrTooManyAttempts          = domerr.NewDomainError("too many attempts", nil).WithType(domerr.LimitExceeded)
	ErrInvalidCredentials       = domerr.NewDomainError("invalid credentials", nil).WithType(domerr.Unauthorized)
	ErrAccountNotActivated      = domerr.NewDomainError("account is not activated", nil).WithType(domerr.Unauthorized)
	ErrAccountSuspended         = domerr.NewDomainError("account is suspended", nil).WithType(domerr.Forbidden)
	ErrSessionInvalid           = domerr.NewDomainError("session is invalid or expired", nil).WithType(domerr.Unauthorized)
	ErrInvalidTOTPToken         = domerr.NewDomainError("invalid TOTP token", nil).WithType(domerr.Unauthorized)
	ErrInvalidTOTPCode          = domerr.NewDomainError("invalid TOTP code", nil).WithType(domerr.Unauthorized)
	ErrTOTPAlreadyEnabled       = domerr.NewDomainError("TOTP is already enabled", nil).WithType(domerr.Conflict)
	ErrTOTPSetupExpired         = domerr.NewDomainError("TOTP setup has expired or was not started", nil).WithType(domerr.Validation)
	ErrPasswordResetCodeInvalid = domerr.NewDomainError("invalid or expired password reset code", nil).WithType(domerr.Validation)
	ErrInvalidCurrentPassword   = domerr.NewDomainError("current password is incorrect", nil).WithType(domerr.Unauthorized)
)

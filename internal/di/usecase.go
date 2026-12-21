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

package di

import (
	"github.com/ReallyWeirdCat/brainiac/internal/transport"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/auth"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/mail"
	"go.uber.org/fx"
)

var UsecaseModule = fx.Module(
	"usecase",
	fx.Provide(
		fx.Annotate(
			mail.NewSendEmailUsecase,
			fx.As(new(auth.EmailSender), fx.Self()),
		),
		fx.Annotate(
			auth.NewRegistrationBeginUsecase,
			fx.As(new(transport.RegistrationBeginUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewRegistrationFinishUsecase,
			fx.As(new(transport.RegistrationFinishUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewLoginUsecase,
			fx.As(new(transport.LoginUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewConfirmTOTPUsecase,
			fx.As(new(transport.ConfirmTOTPUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewRefreshSessionUsecase,
			fx.As(new(transport.RefreshSessionUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewLogoutUsecase,
			fx.As(new(transport.LogoutUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewAuthenticateUsecase,
			fx.As(new(transport.SessionAuthenticator), fx.Self()),
		),
		fx.Annotate(
			auth.NewTOTPSetupUsecase,
			fx.As(new(transport.TOTPSetupUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewTOTPEnableUsecase,
			fx.As(new(transport.TOTPEnableUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewPasswordResetBeginUsecase,
			fx.As(new(transport.PasswordResetBeginUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewPasswordResetFinishUsecase,
			fx.As(new(transport.PasswordResetFinishUsecase), fx.Self()),
		),
		fx.Annotate(
			auth.NewPasswordChangeUsecase,
			fx.As(new(transport.PasswordChangeUsecase), fx.Self()),
		),
	),
)

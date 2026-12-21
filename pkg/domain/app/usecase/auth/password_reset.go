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
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/mail"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

const maxPasswordResetAttempts = 5

type PasswordResetBeginUsecase struct {
	uow          ports.UnitOfWorkProvider
	pendingCache ports.Cache[entity.PendingPasswordReset]
	emailSender  EmailSender
	logger       ports.Logger
	delay        func(context.Context)
	resetTTL     time.Duration
}

func NewPasswordResetBeginUsecase(
	uow ports.UnitOfWorkProvider,
	pendingCache ports.Cache[entity.PendingPasswordReset],
	emailSender EmailSender,
	logger ports.Logger,
	config config.AppConfigProvider,
) *PasswordResetBeginUsecase {
	return &PasswordResetBeginUsecase{
		uow:          uow,
		pendingCache: pendingCache,
		emailSender:  emailSender,
		logger:       logger,
		delay:        randomDelay,
		resetTTL:     config.Get().Security.Passwords.ResetCodeTTL,
	}
}

func (u *PasswordResetBeginUsecase) Execute(ctx context.Context, req PasswordResetBeginRequest) (*PasswordResetBeginResponse, error) {
	email, err := valueobject.NewEmail(req.Email)
	if err != nil {
		return nil, err
	}

	u.delay(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	uow, err := u.uow.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create unit of work: %w", err)
	}
	credential, err := uow.AppUserCredential().GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			// Do not reveal whether the email is registered.
			return &PasswordResetBeginResponse{}, nil
		}
		return nil, fmt.Errorf("find credential by email: %w", err)
	}

	pending, err := entity.NewPendingPasswordReset(credential.AppUserGUID, u.resetTTL)
	if err != nil {
		return nil, fmt.Errorf("create password reset code: %w", err)
	}

	ttl := pending.ExpireAt.Sub(pending.CreatedAt)
	acquired, err := u.pendingCache.SetNX(ctx, email.String(), pending, ttl)
	if err != nil {
		return nil, fmt.Errorf("store password reset code: %w", err)
	}
	if !acquired {
		return &PasswordResetBeginResponse{}, nil
	}

	if _, err := u.emailSender.Execute(ctx, mail.SendEmailRequest{
		To:      []string{email.String()},
		Subject: "Brainiac Password Reset",
		Body:    "Your password reset code is " + pending.Code.String(),
		IsHTML:  false,
	}); err != nil {
		deleteErr := u.pendingCache.Delete(ctx, email.String())
		if deleteErr != nil {
			return nil, errors.Join(
				fmt.Errorf("send password reset email: %w", err),
				fmt.Errorf("delete password reset code: %w", deleteErr),
			)
		}
		return nil, fmt.Errorf("send password reset email: %w", err)
	}

	u.logger.WithContext(ctx).Info("password reset code requested", "user_guid", credential.AppUserGUID.String())
	return &PasswordResetBeginResponse{}, nil
}

type PasswordResetFinishUsecase struct {
	uow          ports.UnitOfWorkProvider
	pendingCache ports.Cache[entity.PendingPasswordReset]
	hasher       ports.PasswordHasher
	pwdChecker   ports.CompromisedPasswordChecker
	logger       ports.Logger
}

func NewPasswordResetFinishUsecase(
	uow ports.UnitOfWorkProvider,
	pendingCache ports.Cache[entity.PendingPasswordReset],
	hasher ports.PasswordHasher,
	pwdChecker ports.CompromisedPasswordChecker,
	logger ports.Logger,
) *PasswordResetFinishUsecase {
	return &PasswordResetFinishUsecase{
		uow:          uow,
		pendingCache: pendingCache,
		hasher:       hasher,
		pwdChecker:   pwdChecker,
		logger:       logger,
	}
}

func (u *PasswordResetFinishUsecase) Execute(ctx context.Context, req PasswordResetFinishRequest) error {
	email, err := valueobject.NewEmail(req.Email)
	if err != nil {
		return err
	}
	code, err := valueobject.ConfirmationCodeFromString(req.ConfirmationCode)
	if err != nil {
		return ErrPasswordResetCodeInvalid.FromError(err)
	}
	password, err := valueobject.NewPassword(req.NewPassword)
	if err != nil {
		return err
	}
	compromised, err := u.pwdChecker.IsCompromised(string(password))
	if err != nil {
		return fmt.Errorf("check compromised password: %w", err)
	}
	if compromised {
		return valueobject.ErrCompromisedPassword
	}

	pending, err := u.pendingCache.Get(ctx, email.String())
	if err != nil {
		return fmt.Errorf("get pending password reset: %w", err)
	}
	if pending == nil || !pending.IsValid() {
		if pending != nil {
			_ = u.pendingCache.Delete(ctx, email.String())
		}
		return ErrPasswordResetCodeInvalid
	}
	if subtle.ConstantTimeCompare([]byte(code.String()), []byte(pending.Code.String())) != 1 {
		return u.recordFailedAttempt(ctx, email.String(), pending)
	}

	uow, err := u.uow.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin password reset transaction: %w", err)
	}
	defer uow.Rollback(ctx)

	credential, err := uow.AppUserCredential().GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return ErrPasswordResetCodeInvalid.FromError(err)
		}
		return fmt.Errorf("find credential by email: %w", err)
	}
	if _, err := uow.AppUser().Get(ctx, credential.AppUserGUID); err != nil {
		if errors.Is(err, repository.ErrEntityNotFound) {
			return ErrPasswordResetCodeInvalid.FromError(err)
		}
		return fmt.Errorf("get user: %w", err)
	}

	passwordHash, err := u.hasher.Hash(string(password))
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	credential.PasswordHash = passwordHash
	if _, err := uow.AppUserCredential().Save(ctx, credential); err != nil {
		return fmt.Errorf("save user credential: %w", err)
	}
	if err := uow.AppUserSession().DeleteAllByAppUserGUID(ctx, credential.AppUserGUID); err != nil {
		return fmt.Errorf("invalidate sessions: %w", err)
	}

	if err := uow.Commit(ctx); err != nil {
		return fmt.Errorf("commit password reset: %w", err)
	}
	if err := u.pendingCache.Delete(ctx, email.String()); err != nil {
		u.logger.WithContext(ctx).Warn("failed to delete password reset code after completion", "error", err)
	}
	u.logger.WithContext(ctx).Info("password reset completed", "user_guid", credential.AppUserGUID.String())
	return nil
}

func (u *PasswordResetFinishUsecase) recordFailedAttempt(ctx context.Context, key string, pending *entity.PendingPasswordReset) error {
	pending.Attempts++
	if pending.Attempts >= maxPasswordResetAttempts {
		if err := u.pendingCache.Delete(ctx, key); err != nil {
			return fmt.Errorf("delete pending password reset: %w", err)
		}
		return ErrTooManyAttempts
	}

	ttl := time.Until(pending.ExpireAt)
	if ttl <= 0 {
		_ = u.pendingCache.Delete(ctx, key)
		return ErrPasswordResetCodeInvalid
	}
	if err := u.pendingCache.Set(ctx, key, *pending, ttl); err != nil {
		return fmt.Errorf("update pending password reset: %w", err)
	}
	return ErrPasswordResetCodeInvalid
}

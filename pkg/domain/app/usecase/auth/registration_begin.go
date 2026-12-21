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
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/mail"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

type EmailSender interface {
	Execute(ctx context.Context, req mail.SendEmailRequest) (*mail.SendEmailResponse, error)
}

type RegistrationBeginUsecase struct {
	uow          ports.UnitOfWorkProvider
	pendingCache ports.Cache[entity.PendingRegistration]
	hasher       ports.PasswordHasher
	pwdChecker   ports.CompromisedPasswordChecker
	logger       ports.Logger
	emailSender  EmailSender
	config       config.AppConfig
	delay        func(context.Context)
}

func NewRegistrationBeginUsecase(
	uow ports.UnitOfWorkProvider,
	pendingCache ports.Cache[entity.PendingRegistration],
	hasher ports.PasswordHasher,
	pwdChecker ports.CompromisedPasswordChecker,
	logger ports.Logger,
	sendEmailUsecase EmailSender,
	config config.AppConfigProvider,
) *RegistrationBeginUsecase {
	return &RegistrationBeginUsecase{
		uow:          uow,
		pendingCache: pendingCache,
		hasher:       hasher,
		pwdChecker:   pwdChecker,
		logger:       logger,
		emailSender:  sendEmailUsecase,
		config:       config.Get(),
		delay:        randomDelay,
	}
}

func (r *RegistrationBeginUsecase) Execute(ctx context.Context, req RegistrationBeginRequest) (*RegistrationBeginResponse, error) {
	if !r.config.Registration.Enable {
		return nil, ErrRegistrationDisabled
	}

	r.delay(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	email, err := valueobject.NewEmail(req.Email)
	if err != nil {
		return nil, err
	}
	username, err := valueobject.NewUsername(req.Username)
	if err != nil {
		return nil, err
	}
	password, err := valueobject.NewPassword(req.Password)
	if err != nil {
		return nil, err
	}

	passwordCompromised, err := r.pwdChecker.IsCompromised(string(password))
	if err != nil {
		return nil, fmt.Errorf("check compromised password: %w", err)
	}
	if passwordCompromised {
		return nil, valueobject.ErrCompromisedPassword
	}

	uow, err := r.uow.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create unit of work: %w", err)
	}

	usernameTaken, err := uow.AppUser().ExistsByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("check username availability: %w", err)
	}
	if usernameTaken {
		return nil, ErrUsernameTaken
	}

	existingCredential, err := uow.AppUserCredential().GetByEmail(ctx, email)
	if err != nil && !errors.Is(err, repository.ErrEntityNotFound) {
		return nil, fmt.Errorf("find credential by email: %w", err)
	}

	response := &RegistrationBeginResponse{Username: username.String()}

	if existingCredential != nil {
		// Proceed as if the email is not registered to prevent enumeration.
		r.logger.WithContext(ctx).Warn("registration requested for existing credential",
			"user_guid", existingCredential.AppUserGUID.String())
		return response, nil
	}

	passwordHash, err := r.hasher.Hash(string(password))
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	pending, err := entity.NewPendingRegistration(username, email, passwordHash, r.config.Registration.CodeTTL)
	if err != nil {
		return nil, fmt.Errorf("create registration code: %w", err)
	}

	ttl := pending.ExpireAt.Sub(pending.CreatedAt)
	acquired, err := r.pendingCache.SetNX(ctx, username.String(), pending, ttl)
	if err != nil {
		return nil, fmt.Errorf("store registration code: %w", err)
	}
	if !acquired {
		return nil, ErrCodeAlreadySent
	}

	_, err = r.emailSender.Execute(ctx, mail.SendEmailRequest{
		To:      []string{email.String()},
		Subject: "Brainiac Registration",
		Body:    "Your registration code is " + pending.Code.String(),
		IsHTML:  false,
	})
	if err != nil {
		sendErr := fmt.Errorf("send registration email: %w", err)
		if deleteErr := r.pendingCache.Delete(ctx, username.String()); deleteErr != nil {
			return nil, errors.Join(sendErr, fmt.Errorf("delete registration code: %w", deleteErr))
		}
		return nil, sendErr
	}

	r.logger.WithContext(ctx).Info("registration code requested")
	return response, nil
}

func randomDelay(ctx context.Context) {
	n, err := rand.Int(rand.Reader, big.NewInt(3))
	if err != nil {
		return
	}
	timer := time.NewTimer(time.Duration(n.Int64()+1) * time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

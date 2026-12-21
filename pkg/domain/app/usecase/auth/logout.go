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
	"fmt"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

type LogoutUsecase struct {
	uow ports.UnitOfWorkProvider
}

func NewLogoutUsecase(uow ports.UnitOfWorkProvider) *LogoutUsecase {
	return &LogoutUsecase{uow: uow}
}

func (u *LogoutUsecase) Execute(ctx context.Context, sessionGUID string) error {
	guid, err := valueobject.NewGUID(sessionGUID)
	if err != nil {
		return ErrSessionInvalid.FromError(err)
	}

	uow, err := u.uow.New(ctx)
	if err != nil {
		return fmt.Errorf("create unit of work: %w", err)
	}
	if err := uow.AppUserSession().Delete(ctx, guid); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

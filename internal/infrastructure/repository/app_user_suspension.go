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

package repository

import (
	"context"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

// Bespoke AppUserSuspension queries live here — methods on *pgAppUserSuspensionRepo for queries that
// are not part of the generic Repository[T] contract (GetByX, ExistsByY,
// GetAllByZ, ...). The generated CRUD methods live in zz_generated_app_user_suspension.go.

func (r *pgAppUserSuspensionRepo) GetActiveByAppUserGUID(ctx context.Context, appUserGUID valueobject.GUID) (*entity.AppUserSuspension, error) {
	m, err := r.q.GetActiveAppUserSuspensionByAppUserGUID(ctx, appUserGUID)
	if err != nil {
		return nil, MapNotFound(err)
	}
	return ptr(entity.AppUserSuspension(m)), nil
}

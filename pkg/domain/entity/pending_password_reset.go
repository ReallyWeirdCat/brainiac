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

package entity

import (
	"errors"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

type PendingPasswordReset struct {
	UserGUID  valueobject.GUID             `json:"user_guid"`
	Code      valueobject.ConfirmationCode `json:"code"`
	Attempts  int                          `json:"attempts"`
	CreatedAt time.Time                    `json:"created_at"`
	ExpireAt  time.Time                    `json:"expire_at"`
}

var _ Entity = &PendingPasswordReset{}

func NewPendingPasswordReset(userGUID valueobject.GUID, ttl time.Duration) (PendingPasswordReset, error) {
	if ttl <= 0 {
		return PendingPasswordReset{}, errors.New("pending password reset TTL must be positive")
	}
	code, err := valueobject.NewConfirmationCode()
	if err != nil {
		return PendingPasswordReset{}, err
	}

	createdAt := time.Now()
	return PendingPasswordReset{
		UserGUID:  userGUID,
		Code:      code,
		CreatedAt: createdAt,
		ExpireAt:  createdAt.Add(ttl),
	}, nil
}

func (p *PendingPasswordReset) IsValid() bool {
	if time.Now().After(p.ExpireAt) {
		return false
	}
	return p.UserGUID.IsValid() && p.Code.IsValid()
}

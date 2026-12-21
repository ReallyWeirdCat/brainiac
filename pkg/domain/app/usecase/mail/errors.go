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

package mail

import domerr "github.com/ReallyWeirdCat/brainiac/pkg/domain/errors"

var (
	ErrNoRecipients     = domerr.NewDomainError("no recipients specified", nil).WithType(domerr.Validation)
	ErrEmptySubject     = domerr.NewDomainError("subject cannot be empty", nil).WithType(domerr.Validation)
	ErrInvalidSubject   = domerr.NewDomainError("subject must not contain line breaks", nil).WithType(domerr.Validation)
	ErrEmptyBody        = domerr.NewDomainError("body cannot be empty", nil).WithType(domerr.Validation)
	ErrInvalidRecipient = domerr.NewDomainError("invalid recipient address", nil).WithType(domerr.Validation)
	ErrInvalidSender    = domerr.NewDomainError("invalid sender address", nil).WithType(domerr.Validation)
	ErrSenderNotSet     = domerr.NewDomainError("sender not set", nil)
)

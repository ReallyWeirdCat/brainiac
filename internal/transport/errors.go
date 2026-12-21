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
	"errors"
	"fmt"
	"net/http"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	domerr "github.com/ReallyWeirdCat/brainiac/pkg/domain/errors"
)

var errInternal = errors.New("internal server error")

type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// clientError is an HTTP-facing error produced by the transport itself, such
// as malformed JSON. It carries a safe message that can be returned to clients.
type clientError struct {
	status  int
	code    string
	message string
	err     error
}

func (e *clientError) Error() string {
	if e.err != nil {
		return fmt.Sprintf("%s: %v", e.message, e.err)
	}
	return e.message
}

func (e *clientError) Unwrap() error {
	return e.err
}

// classifyError translates an error into an HTTP status and a stable error
// code. Unknown errors become 500 without leaking their details.
func classifyError(err error) (status int, code, message string) {
	var ce *clientError
	if errors.As(err, &ce) {
		return ce.status, ce.code, ce.message
	}

	var de domerr.DomainError
	if errors.As(err, &de) {
		switch de.DomainErrorType() {
		case domerr.Validation:
			return http.StatusBadRequest, "validation", "request is invalid"
		case domerr.Unauthorized:
			return http.StatusUnauthorized, "unauthorized", "authentication is required"
		case domerr.Forbidden:
			return http.StatusForbidden, "forbidden", "action is forbidden"
		case domerr.NotFound:
			return http.StatusNotFound, "not_found", "resource not found"
		case domerr.Conflict:
			return http.StatusConflict, "conflict", "resource conflict"
		case domerr.InvalidState:
			return http.StatusConflict, "invalid_state", "resource is in an invalid state"
		case domerr.PreconditionFailed:
			return http.StatusPreconditionFailed, "precondition_failed", "precondition failed"
		case domerr.LimitExceeded:
			return http.StatusTooManyRequests, "limit_exceeded", "too many requests"
		}
	}

	return http.StatusInternalServerError, "internal", "internal server error"
}

func writeError(w http.ResponseWriter, logger ports.Logger, err error) {
	status, code, message := classifyError(err)
	if status >= http.StatusInternalServerError {
		logger.Error("http request failed", "status", status, "error", err)
	} else {
		logger.Debug("http request rejected", "status", status, "code", code)
	}

	if writeErr := writeJSON(w, status, errorResponse{
		Error: errorBody{
			Code:    code,
			Message: message,
		},
	}); writeErr != nil {
		logger.Error("failed to write HTTP error response", "error", writeErr)
	}
}

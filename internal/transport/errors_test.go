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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	domerr "github.com/ReallyWeirdCat/brainiac/pkg/domain/errors"
)

func TestClassifyError(t *testing.T) {
	domainError := func(errorType domerr.DomainErrorType) error {
		return domerr.NewDomainError("domain failure", nil).WithType(errorType)
	}

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "validation",
			err:        domainError(domerr.Validation),
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation",
		},
		{
			name:       "unauthorized",
			err:        domainError(domerr.Unauthorized),
			wantStatus: http.StatusUnauthorized,
			wantCode:   "unauthorized",
		},
		{
			name:       "forbidden",
			err:        domainError(domerr.Forbidden),
			wantStatus: http.StatusForbidden,
			wantCode:   "forbidden",
		},
		{
			name:       "not found",
			err:        domainError(domerr.NotFound),
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
		{
			name:       "conflict",
			err:        domainError(domerr.Conflict),
			wantStatus: http.StatusConflict,
			wantCode:   "conflict",
		},
		{
			name:       "invalid state",
			err:        domainError(domerr.InvalidState),
			wantStatus: http.StatusConflict,
			wantCode:   "invalid_state",
		},
		{
			name:       "precondition failed",
			err:        domainError(domerr.PreconditionFailed),
			wantStatus: http.StatusPreconditionFailed,
			wantCode:   "precondition_failed",
		},
		{
			name:       "limit exceeded",
			err:        domainError(domerr.LimitExceeded),
			wantStatus: http.StatusTooManyRequests,
			wantCode:   "limit_exceeded",
		},
		{
			name:       "unspecified domain error",
			err:        domainError(domerr.Unspecified),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal",
		},
		{
			name:       "wrapped domain error",
			err:        fmt.Errorf("wrapped: %w", domainError(domerr.Validation)),
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation",
		},
		{
			name: "client error",
			err: &clientError{
				status:  http.StatusRequestEntityTooLarge,
				code:    "payload_too_large",
				message: "request body is too large",
			},
			wantStatus: http.StatusRequestEntityTooLarge,
			wantCode:   "payload_too_large",
		},
		{
			name:       "plain error",
			err:        errors.New("boom"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, code, message := classifyError(tt.err)
			if status != tt.wantStatus {
				t.Errorf("status = %d, want %d", status, tt.wantStatus)
			}
			if code != tt.wantCode {
				t.Errorf("code = %q, want %q", code, tt.wantCode)
			}
			if message == "" {
				t.Error("message is empty")
			}
		})
	}
}

func TestWriteError(t *testing.T) {
	logger := &captureLogger{}
	recorder := httptest.NewRecorder()

	writeError(recorder, logger, domerr.NewDomainError("username taken", nil).WithType(domerr.Conflict))

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusConflict)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}

	var body errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != "conflict" {
		t.Errorf("code = %q, want %q", body.Error.Code, "conflict")
	}
	if body.Error.Message != "resource conflict" {
		t.Errorf("message = %q, want %q", body.Error.Message, "resource conflict")
	}
}

func TestWriteErrorHidesInternalDetails(t *testing.T) {
	logger := &captureLogger{}
	recorder := httptest.NewRecorder()

	writeError(recorder, logger, errors.New("database exploded"))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	var body errorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != "internal" {
		t.Errorf("code = %q, want %q", body.Error.Code, "internal")
	}
	if body.Error.Message != "internal server error" {
		t.Errorf("message = %q, want %q", body.Error.Message, "internal server error")
	}
}

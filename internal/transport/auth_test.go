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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	usecaseauth "github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/auth"
	domerr "github.com/ReallyWeirdCat/brainiac/pkg/domain/errors"
)

func TestAuthHandlerRegistrationBegin(t *testing.T) {
	validBody := `{"username":"alice","email":"alice@example.com","password":"correct-horse-battery-staple"}`

	tests := []struct {
		name         string
		body         string
		response     *usecaseauth.RegistrationBeginResponse
		usecaseErr   error
		wantStatus   int
		wantUsername string
		wantCode     string
		wantCalls    int
	}{
		{
			name:         "success",
			body:         validBody,
			response:     &usecaseauth.RegistrationBeginResponse{Username: "alice"},
			wantStatus:   http.StatusOK,
			wantUsername: "alice",
			wantCalls:    1,
		},
		{
			name:       "validation error",
			body:       validBody,
			usecaseErr: domerr.NewDomainError("invalid email", nil).WithType(domerr.Validation),
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation",
			wantCalls:  1,
		},
		{
			name:       "conflict error",
			body:       validBody,
			usecaseErr: domerr.NewDomainError("username taken", nil).WithType(domerr.Conflict),
			wantStatus: http.StatusConflict,
			wantCode:   "conflict",
			wantCalls:  1,
		},
		{
			name:       "malformed JSON",
			body:       `{"username":`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_request",
		},
		{
			name:       "unknown field",
			body:       `{"username":"alice","email":"alice@example.com","password":"secret","extra":1}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_request",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeRegistrationBeginUsecase{
				response: tt.response,
				err:      tt.usecaseErr,
			}
			handler := NewAuthHandler(&captureLogger{}, AuthHandlerDeps{RegistrationBegin: fake})

			request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/registration/begin", strings.NewReader(tt.body))
			recorder := httptest.NewRecorder()
			handler.handleRegistrationBegin(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if fake.calls != tt.wantCalls {
				t.Errorf("usecase calls = %d, want %d", fake.calls, tt.wantCalls)
			}

			if tt.wantCode != "" {
				var body errorResponse
				if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode error response: %v", err)
				}
				if body.Error.Code != tt.wantCode {
					t.Errorf("code = %q, want %q", body.Error.Code, tt.wantCode)
				}
				return
			}

			var body registrationBeginResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Username != tt.wantUsername {
				t.Errorf("username = %q, want %q", body.Username, tt.wantUsername)
			}
		})
	}
}

func TestAuthHandlerRegistrationBeginMapsRequest(t *testing.T) {
	fake := &fakeRegistrationBeginUsecase{
		response: &usecaseauth.RegistrationBeginResponse{Username: "alice"},
	}
	handler := NewAuthHandler(&captureLogger{}, AuthHandlerDeps{RegistrationBegin: fake})

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/registration/begin",
		strings.NewReader(`{"username":"alice","email":"alice@example.com","password":"secret"}`))
	handler.handleRegistrationBegin(httptest.NewRecorder(), request)

	want := usecaseauth.RegistrationBeginRequest{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "secret",
	}
	if fake.gotRequest != want {
		t.Errorf("usecase request = %+v, want %+v", fake.gotRequest, want)
	}
}

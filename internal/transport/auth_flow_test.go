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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	usecaseauth "github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/auth"
	domerr "github.com/ReallyWeirdCat/brainiac/pkg/domain/errors"
)

type fakeRegistrationFinishUsecase struct {
	got   usecaseauth.RegistrationFinishRequest
	resp  *usecaseauth.RegistrationFinishResponse
	err   error
	calls int
}

func (f *fakeRegistrationFinishUsecase) Execute(_ context.Context, req usecaseauth.RegistrationFinishRequest) (*usecaseauth.RegistrationFinishResponse, error) {
	f.calls++
	f.got = req
	return f.resp, f.err
}

type fakeLoginUsecase struct {
	got   usecaseauth.LoginRequest
	resp  *usecaseauth.LoginResponse
	err   error
	calls int
}

func (f *fakeLoginUsecase) Execute(_ context.Context, req usecaseauth.LoginRequest) (*usecaseauth.LoginResponse, error) {
	f.calls++
	f.got = req
	return f.resp, f.err
}

type fakeConfirmTOTPUsecase struct {
	got   usecaseauth.ConfirmTOTPRequest
	resp  *usecaseauth.ConfirmTOTPResponse
	err   error
	calls int
}

func (f *fakeConfirmTOTPUsecase) Execute(_ context.Context, req usecaseauth.ConfirmTOTPRequest) (*usecaseauth.ConfirmTOTPResponse, error) {
	f.calls++
	f.got = req
	return f.resp, f.err
}

type fakeRefreshSessionUsecase struct {
	got   usecaseauth.RefreshRequest
	resp  *usecaseauth.RefreshResponse
	err   error
	calls int
}

func (f *fakeRefreshSessionUsecase) Execute(_ context.Context, req usecaseauth.RefreshRequest) (*usecaseauth.RefreshResponse, error) {
	f.calls++
	f.got = req
	return f.resp, f.err
}

type fakeLogoutUsecase struct {
	sessionGUID string
	err         error
	calls       int
}

func (f *fakeLogoutUsecase) Execute(_ context.Context, sessionGUID string) error {
	f.calls++
	f.sessionGUID = sessionGUID
	return f.err
}

type fakeSessionAuthenticator struct {
	got       usecaseauth.AuthenticateRequest
	principal *usecaseauth.SessionPrincipal
	err       error
	calls     int
}

func (f *fakeSessionAuthenticator) Execute(_ context.Context, req usecaseauth.AuthenticateRequest) (*usecaseauth.SessionPrincipal, error) {
	f.calls++
	f.got = req
	return f.principal, f.err
}

type fakeTOTPSetupUsecase struct {
	got   usecaseauth.TOTPSetupRequest
	resp  *usecaseauth.TOTPSetupResponse
	err   error
	calls int
}

func (f *fakeTOTPSetupUsecase) Execute(_ context.Context, req usecaseauth.TOTPSetupRequest) (*usecaseauth.TOTPSetupResponse, error) {
	f.calls++
	f.got = req
	return f.resp, f.err
}

type fakeTOTPEnableUsecase struct {
	got   usecaseauth.TOTPEnableRequest
	err   error
	calls int
}

func (f *fakeTOTPEnableUsecase) Execute(_ context.Context, req usecaseauth.TOTPEnableRequest) error {
	f.calls++
	f.got = req
	return f.err
}

type fakePasswordResetBeginUsecase struct {
	got   usecaseauth.PasswordResetBeginRequest
	calls int
}

func (f *fakePasswordResetBeginUsecase) Execute(_ context.Context, req usecaseauth.PasswordResetBeginRequest) (*usecaseauth.PasswordResetBeginResponse, error) {
	f.calls++
	f.got = req
	return &usecaseauth.PasswordResetBeginResponse{}, nil
}

type fakePasswordResetFinishUsecase struct {
	got   usecaseauth.PasswordResetFinishRequest
	calls int
}

func (f *fakePasswordResetFinishUsecase) Execute(_ context.Context, req usecaseauth.PasswordResetFinishRequest) error {
	f.calls++
	f.got = req
	return nil
}

type fakePasswordChangeUsecase struct {
	got   usecaseauth.PasswordChangeRequest
	calls int
}

func (f *fakePasswordChangeUsecase) Execute(_ context.Context, req usecaseauth.PasswordChangeRequest) error {
	f.calls++
	f.got = req
	return nil
}

type authFlowFakes struct {
	finish              *fakeRegistrationFinishUsecase
	login               *fakeLoginUsecase
	confirm             *fakeConfirmTOTPUsecase
	refresh             *fakeRefreshSessionUsecase
	logout              *fakeLogoutUsecase
	authenticator       *fakeSessionAuthenticator
	totpSetup           *fakeTOTPSetupUsecase
	totpEnable          *fakeTOTPEnableUsecase
	passwordResetBegin  *fakePasswordResetBeginUsecase
	passwordResetFinish *fakePasswordResetFinishUsecase
	passwordChange      *fakePasswordChangeUsecase
}

func newAuthFlowRouter() (http.Handler, *authFlowFakes) {
	logger := &captureLogger{}
	fakes := &authFlowFakes{
		finish:              &fakeRegistrationFinishUsecase{},
		login:               &fakeLoginUsecase{},
		confirm:             &fakeConfirmTOTPUsecase{},
		refresh:             &fakeRefreshSessionUsecase{},
		logout:              &fakeLogoutUsecase{},
		authenticator:       &fakeSessionAuthenticator{},
		totpSetup:           &fakeTOTPSetupUsecase{},
		totpEnable:          &fakeTOTPEnableUsecase{},
		passwordResetBegin:  &fakePasswordResetBeginUsecase{},
		passwordResetFinish: &fakePasswordResetFinishUsecase{},
		passwordChange:      &fakePasswordChangeUsecase{},
	}
	handler := NewAuthHandler(logger, AuthHandlerDeps{
		RegistrationBegin:   &fakeRegistrationBeginUsecase{},
		RegistrationFinish:  fakes.finish,
		Login:               fakes.login,
		ConfirmTOTP:         fakes.confirm,
		RefreshSession:      fakes.refresh,
		Logout:              fakes.logout,
		Authenticator:       fakes.authenticator,
		TOTPSetup:           fakes.totpSetup,
		TOTPEnable:          fakes.totpEnable,
		PasswordResetBegin:  fakes.passwordResetBegin,
		PasswordResetFinish: fakes.passwordResetFinish,
		PasswordChange:      fakes.passwordChange,
	})
	return NewRouter(logger, handler), fakes
}

func TestAuthFlowRoutes(t *testing.T) {
	router, fakes := newAuthFlowRouter()

	t.Run("registration finish", func(t *testing.T) {
		fakes.finish.resp = &usecaseauth.RegistrationFinishResponse{GUID: "user-guid", Username: "alice"}
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/registration/finish",
			strings.NewReader(`{"username":"alice","confirmation_code":"123456"}`))
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201", recorder.Code)
		}
		if fakes.finish.calls != 1 || fakes.finish.got.Username != "alice" || fakes.finish.got.ConfirmationCode != "123456" {
			t.Errorf("finish request = %+v", fakes.finish.got)
		}
	})

	t.Run("login", func(t *testing.T) {
		fakes.login.resp = &usecaseauth.LoginResponse{
			GUID:         "user-guid",
			Username:     "alice",
			AccessToken:  "access",
			RefreshToken: "refresh",
		}
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
			strings.NewReader(`{"username":"alice","password":"secret"}`))
		request.RemoteAddr = "192.0.2.1:1234"
		request.Header.Set("User-Agent", "test-agent")
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		if fakes.login.got.ClientIP != "192.0.2.1" || fakes.login.got.UserAgent != "test-agent" {
			t.Errorf("login metadata = %q / %q", fakes.login.got.ClientIP, fakes.login.got.UserAgent)
		}
		var body loginResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.AccessToken != "access" || body.RefreshToken != "refresh" {
			t.Errorf("response tokens = %q / %q", body.AccessToken, body.RefreshToken)
		}
	})

	t.Run("TOTP confirmation", func(t *testing.T) {
		fakes.confirm.resp = &usecaseauth.ConfirmTOTPResponse{
			GUID:         "user-guid",
			Username:     "alice",
			AccessToken:  "access",
			RefreshToken: "refresh",
		}
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/totp/confirm",
			strings.NewReader(`{"temp_totp_token":"temp","totp_code":"123456"}`))
		request.RemoteAddr = "192.0.2.1:1234"
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		if fakes.confirm.got.TempTOTPToken != "temp" || fakes.confirm.got.TOTPCode != "123456" {
			t.Errorf("confirm request = %+v", fakes.confirm.got)
		}
	})

	t.Run("token refresh", func(t *testing.T) {
		fakes.refresh.resp = &usecaseauth.RefreshResponse{AccessToken: "new-access"}
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh",
			strings.NewReader(`{"refresh_token":"refresh"}`))
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		var body refreshResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.AccessToken != "new-access" {
			t.Errorf("access token = %q", body.AccessToken)
		}
	})

	t.Run("password reset begin", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/reset/begin",
			strings.NewReader(`{"email":"alice@example.com"}`))
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		if fakes.passwordResetBegin.got.Email != "alice@example.com" {
			t.Errorf("email = %q", fakes.passwordResetBegin.got.Email)
		}
	})

	t.Run("password reset finish", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/reset/finish",
			strings.NewReader(`{"email":"alice@example.com","confirmation_code":"123456","new_password":"NewPass1!"}`))
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", recorder.Code)
		}
		if fakes.passwordResetFinish.got.Email != "alice@example.com" || fakes.passwordResetFinish.got.NewPassword != "NewPass1!" {
			t.Errorf("reset finish request = %+v", fakes.passwordResetFinish.got)
		}
	})
}

func TestProtectedAuthRoutes(t *testing.T) {
	router, fakes := newAuthFlowRouter()
	fakes.authenticator.principal = &usecaseauth.SessionPrincipal{
		UserGUID:    "user-guid",
		SessionGUID: "session-guid",
		Username:    "alice",
	}

	t.Run("logout requires bearer token", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil))

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", recorder.Code)
		}
		if fakes.authenticator.calls != 0 {
			t.Error("authenticator was called without a token")
		}
	})

	t.Run("logout", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		request.Header.Set("Authorization", "Bearer access")
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", recorder.Code)
		}
		if fakes.logout.calls != 1 || fakes.logout.sessionGUID != "session-guid" {
			t.Errorf("logout session = %q, calls=%d", fakes.logout.sessionGUID, fakes.logout.calls)
		}
	})

	t.Run("session", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
		request.Header.Set("Authorization", "Bearer access")
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		var body sessionResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.UserGUID != "user-guid" || body.SessionGUID != "session-guid" {
			t.Errorf("session response = %+v", body)
		}
	})

	t.Run("TOTP setup", func(t *testing.T) {
		fakes.totpSetup.resp = &usecaseauth.TOTPSetupResponse{
			Secret:          "secret",
			ProvisioningURI: "otpauth://totp/Brainiac:alice?secret=secret",
		}
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/totp/setup", nil)
		request.Header.Set("Authorization", "Bearer access")
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", recorder.Code)
		}
		if fakes.totpSetup.got.UserGUID != "user-guid" {
			t.Errorf("setup user guid = %q", fakes.totpSetup.got.UserGUID)
		}
		var body totpSetupResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.Secret != "secret" || body.ProvisioningURI == "" {
			t.Errorf("setup response = %+v", body)
		}
	})

	t.Run("TOTP enable", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/totp/enable",
			strings.NewReader(`{"totp_code":"123456"}`))
		request.Header.Set("Authorization", "Bearer access")
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", recorder.Code)
		}
		if fakes.totpEnable.got.UserGUID != "user-guid" || fakes.totpEnable.got.TOTPCode != "123456" {
			t.Errorf("enable request = %+v", fakes.totpEnable.got)
		}
	})

	t.Run("password change", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/change",
			strings.NewReader(`{"current_password":"OldPass1!","new_password":"NewPass1!"}`))
		request.Header.Set("Authorization", "Bearer access")
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", recorder.Code)
		}
		if fakes.passwordChange.got.UserGUID != "user-guid" || fakes.passwordChange.got.CurrentPassword != "OldPass1!" {
			t.Errorf("password change request = %+v", fakes.passwordChange.got)
		}
	})

	t.Run("invalid bearer token", func(t *testing.T) {
		fakes.authenticator.err = domerr.NewDomainError("invalid session", nil).WithType(domerr.Unauthorized)
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
		request.Header.Set("Authorization", "Bearer bad")
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", recorder.Code)
		}
	})
}

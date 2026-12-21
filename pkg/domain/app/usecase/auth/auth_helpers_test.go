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
	"strings"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

type fakeAppUserSessionRepository struct {
	repository.AppUserSessionRepository
	session        *entity.AppUserSession
	getErr         error
	createErr      error
	saveErr        error
	deleteErr      error
	getCalls       int
	createCalls    int
	saveCalls      int
	deleteCalls    int
	deletedGUID    valueobject.GUID
	deleteAllCalls int
	deletedAllGUID valueobject.GUID
}

func (f *fakeAppUserSessionRepository) Get(_ context.Context, _ valueobject.GUID) (*entity.AppUserSession, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.session == nil {
		return nil, repository.ErrEntityNotFound
	}
	return f.session, nil
}

func (f *fakeAppUserSessionRepository) Create(_ context.Context, obj *entity.AppUserSession) (*entity.AppUserSession, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}
	f.session = obj
	return obj, nil
}

func (f *fakeAppUserSessionRepository) Save(_ context.Context, obj *entity.AppUserSession) (*entity.AppUserSession, error) {
	f.saveCalls++
	if f.saveErr != nil {
		return nil, f.saveErr
	}
	f.session = obj
	return obj, nil
}

func (f *fakeAppUserSessionRepository) Delete(_ context.Context, guid valueobject.GUID) error {
	f.deleteCalls++
	f.deletedGUID = guid
	return f.deleteErr
}

func (f *fakeAppUserSessionRepository) DeleteAllByAppUserGUID(_ context.Context, guid valueobject.GUID) error {
	f.deleteAllCalls++
	f.deletedAllGUID = guid
	return f.deleteErr
}

type fakeAppUserSuspensionRepository struct {
	repository.AppUserSuspensionRepository
	suspension *entity.AppUserSuspension
	err        error
	calls      int
}

func (f *fakeAppUserSuspensionRepository) GetActiveByAppUserGUID(_ context.Context, _ valueobject.GUID) (*entity.AppUserSuspension, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if f.suspension == nil {
		return nil, repository.ErrEntityNotFound
	}
	return f.suspension, nil
}

type fakeTOTPSecretRepository struct {
	repository.TOTPSecretRepository
	secret      *entity.TOTPSecret
	getErr      error
	updateErr   error
	createErr   error
	getCalls    int
	updateCalls int
	createCalls int
}

func (f *fakeTOTPSecretRepository) Get(_ context.Context, _ valueobject.GUID) (*entity.TOTPSecret, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.secret == nil {
		return nil, repository.ErrEntityNotFound
	}
	return f.secret, nil
}

func (f *fakeTOTPSecretRepository) Update(_ context.Context, obj *entity.TOTPSecret) (*entity.TOTPSecret, error) {
	f.updateCalls++
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	f.secret = obj
	return obj, nil
}

func (f *fakeTOTPSecretRepository) Create(_ context.Context, obj *entity.TOTPSecret) (*entity.TOTPSecret, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}
	f.secret = obj
	return obj, nil
}

type fakeTOTPSecretCache struct {
	ports.Cache[entity.TOTPSecret]
	secret      *entity.TOTPSecret
	getErr      error
	setErr      error
	deleteErr   error
	getCalls    int
	setCalls    int
	deleteCalls int
	key         string
	ttl         time.Duration
}

type fakePendingPasswordResetCache struct {
	ports.Cache[entity.PendingPasswordReset]
	pending     *entity.PendingPasswordReset
	getErr      error
	setErr      error
	deleteErr   error
	acquired    bool
	getCalls    int
	setCalls    int
	deleteCalls int
	key         string
	ttl         time.Duration
}

func (f *fakePendingPasswordResetCache) Get(_ context.Context, key string) (*entity.PendingPasswordReset, error) {
	f.getCalls++
	f.key = key
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.pending, nil
}

func (f *fakePendingPasswordResetCache) Set(_ context.Context, key string, value entity.PendingPasswordReset, ttl time.Duration) error {
	f.setCalls++
	f.key = key
	f.pending = &value
	f.ttl = ttl
	return f.setErr
}

func (f *fakePendingPasswordResetCache) SetNX(_ context.Context, key string, value entity.PendingPasswordReset, ttl time.Duration) (bool, error) {
	f.setCalls++
	f.key = key
	f.ttl = ttl
	if f.setErr != nil {
		return false, f.setErr
	}
	if f.acquired {
		f.pending = &value
	}
	return f.acquired, nil
}

func (f *fakePendingPasswordResetCache) Delete(_ context.Context, key string) error {
	f.deleteCalls++
	f.key = key
	f.pending = nil
	return f.deleteErr
}

func (f *fakeTOTPSecretCache) Get(_ context.Context, key string) (*entity.TOTPSecret, error) {
	f.getCalls++
	f.key = key
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.secret, nil
}

func (f *fakeTOTPSecretCache) Set(_ context.Context, key string, value entity.TOTPSecret, ttl time.Duration) error {
	f.setCalls++
	f.key = key
	f.secret = &value
	f.ttl = ttl
	return f.setErr
}

func (f *fakeTOTPSecretCache) Delete(_ context.Context, key string) error {
	f.deleteCalls++
	f.key = key
	f.secret = nil
	return f.deleteErr
}

type fakeGuidProvider struct {
	guid  valueobject.GUID
	err   error
	calls int
}

func (f *fakeGuidProvider) New() (valueobject.GUID, error) {
	f.calls++
	if f.err != nil {
		return "", f.err
	}
	if f.guid == "" {
		return valueobject.GUID("44444444-4444-4444-4444-444444444444"), nil
	}
	return f.guid, nil
}

type fakeTokenProvider struct {
	accessToken  string
	refreshToken string
	totpToken    string

	issueAccessErr  error
	issueRefreshErr error
	issueTOTPErr    error

	issueAccessCalls  int
	issueRefreshCalls int
	issueTOTPCalls    int
	lastUserGUID      string
	lastSessionGUID   string

	accessClaims  *ports.TokenClaims
	refreshClaims *ports.TokenClaims
	totpClaims    *ports.TokenClaims

	validateAccessErr  error
	validateRefreshErr error
	validateTOTPErr    error

	validateAccessCalls  int
	validateRefreshCalls int
	validateTOTPCalls    int
	lastAccessToken      string
	lastRefreshToken     string
	lastTOTPToken        string
}

func (f *fakeTokenProvider) IssueAccessToken(userGUID, sessionGUID string) (string, error) {
	f.issueAccessCalls++
	f.lastUserGUID = userGUID
	f.lastSessionGUID = sessionGUID
	if f.issueAccessErr != nil {
		return "", f.issueAccessErr
	}
	if f.accessToken == "" {
		return "access-token", nil
	}
	return f.accessToken, nil
}

func (f *fakeTokenProvider) IssueRefreshToken(userGUID, sessionGUID string) (string, error) {
	f.issueRefreshCalls++
	f.lastUserGUID = userGUID
	f.lastSessionGUID = sessionGUID
	if f.issueRefreshErr != nil {
		return "", f.issueRefreshErr
	}
	if f.refreshToken == "" {
		return "refresh-token", nil
	}
	return f.refreshToken, nil
}

func (f *fakeTokenProvider) IssueTOTPToken(userGUID string) (string, error) {
	f.issueTOTPCalls++
	f.lastUserGUID = userGUID
	if f.issueTOTPErr != nil {
		return "", f.issueTOTPErr
	}
	if f.totpToken == "" {
		return "totp-token", nil
	}
	return f.totpToken, nil
}

func (f *fakeTokenProvider) ValidateAccessToken(token string) (*ports.TokenClaims, error) {
	f.validateAccessCalls++
	f.lastAccessToken = token
	if f.validateAccessErr != nil {
		return nil, f.validateAccessErr
	}
	return f.accessClaims, nil
}

func (f *fakeTokenProvider) ValidateRefreshToken(token string) (*ports.TokenClaims, error) {
	f.validateRefreshCalls++
	f.lastRefreshToken = token
	if f.validateRefreshErr != nil {
		return nil, f.validateRefreshErr
	}
	return f.refreshClaims, nil
}

func (f *fakeTokenProvider) ValidateTOTPToken(token string) (*ports.TokenClaims, error) {
	f.validateTOTPCalls++
	f.lastTOTPToken = token
	if f.validateTOTPErr != nil {
		return nil, f.validateTOTPErr
	}
	return f.totpClaims, nil
}

type fakeTOTPProvider struct {
	matchedAt         time.Time
	ok                bool
	err               error
	calls             int
	secret            string
	code              string
	generatedSecret   string
	generateErr       error
	generateCalls     int
	provisioningURI   string
	provisioningCalls int
	issuer            string
	account           string
	uriSecret         string
}

func (f *fakeTOTPProvider) Validate(secret, code string) (time.Time, bool, error) {
	f.calls++
	f.secret = secret
	f.code = code
	return f.matchedAt, f.ok, f.err
}

func (f *fakeTOTPProvider) GenerateSecret() (string, error) {
	f.generateCalls++
	if f.generateErr != nil {
		return "", f.generateErr
	}
	if f.generatedSecret == "" {
		return strings.Repeat("A", 64), nil
	}
	return f.generatedSecret, nil
}

func (f *fakeTOTPProvider) ProvisioningURI(issuer, account, secret string) string {
	f.provisioningCalls++
	f.issuer = issuer
	f.account = account
	f.uriSecret = secret
	if f.provisioningURI != "" {
		return f.provisioningURI
	}
	return "otpauth://totp/" + issuer + ":" + account + "?secret=" + secret
}

type authFixture struct {
	uowProvider *fakeUnitOfWorkProvider
	uow         *fakeUnitOfWork
	users       *fakeAppUserRepository
	credentials *fakeAppUserCredentialRepository
	sessions    *fakeAppUserSessionRepository
	suspensions *fakeAppUserSuspensionRepository
	totpSecrets *fakeTOTPSecretRepository
	hasher      *fakePasswordHasher
	tokens      *fakeTokenProvider
	guids       *fakeGuidProvider
	totp        *fakeTOTPProvider
	logger      *fakeLogger
	config      fakeConfigProvider
}

func newAuthFixture() *authFixture {
	users := &fakeAppUserRepository{}
	credentials := &fakeAppUserCredentialRepository{}
	sessions := &fakeAppUserSessionRepository{}
	suspensions := &fakeAppUserSuspensionRepository{}
	totpSecrets := &fakeTOTPSecretRepository{}
	uow := &fakeUnitOfWork{
		users:       users,
		credentials: credentials,
		sessions:    sessions,
		suspensions: suspensions,
		totpSecrets: totpSecrets,
	}
	uowProvider := &fakeUnitOfWorkProvider{uow: uow}

	cfg := config.AppConfig{}
	cfg.Security.JWT.RefreshTokenTTL = time.Hour
	cfg.Security.Passwords.ResetCodeTTL = 5 * time.Minute

	return &authFixture{
		uowProvider: uowProvider,
		uow:         uow,
		users:       users,
		credentials: credentials,
		sessions:    sessions,
		suspensions: suspensions,
		totpSecrets: totpSecrets,
		hasher:      &fakePasswordHasher{},
		tokens:      &fakeTokenProvider{},
		guids:       &fakeGuidProvider{},
		totp:        &fakeTOTPProvider{},
		logger:      &fakeLogger{},
		config:      fakeConfigProvider{cfg: cfg},
	}
}

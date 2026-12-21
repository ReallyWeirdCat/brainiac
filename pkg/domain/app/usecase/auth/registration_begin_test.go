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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/mail"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/entity"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/repository"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/valueobject"
)

type fakeUnitOfWorkProvider struct {
	uow        ports.UnitOfWork
	err        error
	newCalls   int
	beginCalls int
}

func (f *fakeUnitOfWorkProvider) Begin(context.Context) (ports.UnitOfWork, error) {
	f.beginCalls++
	return f.uow, f.err
}

func (f *fakeUnitOfWorkProvider) New(context.Context) (ports.UnitOfWork, error) {
	f.newCalls++
	return f.uow, f.err
}

type fakeUnitOfWork struct {
	ports.UnitOfWork
	users         *fakeAppUserRepository
	credentials   *fakeAppUserCredentialRepository
	sessions      *fakeAppUserSessionRepository
	suspensions   *fakeAppUserSuspensionRepository
	totpSecrets   *fakeTOTPSecretRepository
	commitErr     error
	rollbackErr   error
	commitCalls   int
	rollbackCalls int
}

func (f *fakeUnitOfWork) AppUser() repository.AppUserRepository {
	return f.users
}

func (f *fakeUnitOfWork) AppUserCredential() repository.AppUserCredentialRepository {
	return f.credentials
}

func (f *fakeUnitOfWork) AppUserSession() repository.AppUserSessionRepository {
	return f.sessions
}

func (f *fakeUnitOfWork) AppUserSuspension() repository.AppUserSuspensionRepository {
	return f.suspensions
}

func (f *fakeUnitOfWork) TOTPSecret() repository.TOTPSecretRepository {
	return f.totpSecrets
}

func (f *fakeUnitOfWork) Commit(context.Context) error {
	f.commitCalls++
	return f.commitErr
}

func (f *fakeUnitOfWork) Rollback(context.Context) error {
	f.rollbackCalls++
	return f.rollbackErr
}

type fakeAppUserRepository struct {
	repository.AppUserRepository
	exists             bool
	err                error
	calls              int
	username           valueobject.Username
	user               *entity.AppUser
	getErr             error
	getCalls           int
	getByUsernameErr   error
	getByUsernameCalls int
	createErr          error
	createCalls        int
}

func (f *fakeAppUserRepository) ExistsByUsername(_ context.Context, username valueobject.Username) (bool, error) {
	f.calls++
	f.username = username
	return f.exists, f.err
}

func (f *fakeAppUserRepository) Get(_ context.Context, _ valueobject.GUID) (*entity.AppUser, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.user, nil
}

func (f *fakeAppUserRepository) GetByUsername(_ context.Context, username valueobject.Username) (*entity.AppUser, error) {
	f.getByUsernameCalls++
	f.username = username
	if f.getByUsernameErr != nil {
		return nil, f.getByUsernameErr
	}
	return f.user, nil
}

func (f *fakeAppUserRepository) Create(_ context.Context, obj *entity.AppUser) (*entity.AppUser, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}
	f.user = obj
	return obj, nil
}

type fakeAppUserCredentialRepository struct {
	repository.AppUserCredentialRepository
	credential  *entity.AppUserCredential
	err         error
	calls       int
	email       valueobject.Email
	getErr      error
	getCalls    int
	createErr   error
	createCalls int
	saveErr     error
	saveCalls   int
}

func (f *fakeAppUserCredentialRepository) GetByEmail(_ context.Context, email valueobject.Email) (*entity.AppUserCredential, error) {
	f.calls++
	f.email = email
	return f.credential, f.err
}

func (f *fakeAppUserCredentialRepository) Get(_ context.Context, _ valueobject.GUID) (*entity.AppUserCredential, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.credential, nil
}

func (f *fakeAppUserCredentialRepository) Create(_ context.Context, obj *entity.AppUserCredential) (*entity.AppUserCredential, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}
	f.credential = obj
	return obj, nil
}

func (f *fakeAppUserCredentialRepository) Save(_ context.Context, obj *entity.AppUserCredential) (*entity.AppUserCredential, error) {
	f.saveCalls++
	if f.saveErr != nil {
		return nil, f.saveErr
	}
	f.credential = obj
	return obj, nil
}

type fakePendingRegistrationCache struct {
	ports.Cache[entity.PendingRegistration]
	acquired    bool
	stored      map[string]entity.PendingRegistration
	getErr      error
	setErr      error
	deleteErr   error
	getCalls    int
	setCalls    int
	deleteCalls int
	existsCalls int
	key         string
	value       entity.PendingRegistration
	ttl         time.Duration
	deleteKey   string
}

func (f *fakePendingRegistrationCache) Get(_ context.Context, key string) (*entity.PendingRegistration, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	value, ok := f.stored[key]
	if !ok {
		return nil, nil
	}
	return &value, nil
}

func (f *fakePendingRegistrationCache) Set(_ context.Context, key string, value entity.PendingRegistration, ttl time.Duration) error {
	if f.setErr != nil {
		return f.setErr
	}
	if f.stored == nil {
		f.stored = make(map[string]entity.PendingRegistration)
	}
	f.stored[key] = value
	f.key = key
	f.value = value
	f.ttl = ttl
	return nil
}

func (f *fakePendingRegistrationCache) SetNX(_ context.Context, key string, value entity.PendingRegistration, ttl time.Duration) (bool, error) {
	f.setCalls++
	f.key = key
	f.value = value
	f.ttl = ttl
	if f.acquired {
		if f.stored == nil {
			f.stored = make(map[string]entity.PendingRegistration)
		}
		f.stored[key] = value
	}
	return f.acquired, f.setErr
}

func (f *fakePendingRegistrationCache) Delete(_ context.Context, key string) error {
	f.deleteCalls++
	f.deleteKey = key
	delete(f.stored, key)
	return f.deleteErr
}

func (f *fakePendingRegistrationCache) Exists(context.Context, string) (bool, error) {
	f.existsCalls++
	return false, nil
}

type fakePasswordHasher struct {
	hash           string
	hashErr        error
	compareErr     error
	hashedPassword string
	compareCalls   int
}

func (f *fakePasswordHasher) Hash(password string) (string, error) {
	f.hashedPassword = password
	if f.hashErr != nil {
		return "", f.hashErr
	}
	if f.hash == "" {
		return "hashed-password", nil
	}
	return f.hash, nil
}

func (f *fakePasswordHasher) Compare(string, string) error {
	f.compareCalls++
	return f.compareErr
}

type fakeCompromisedPasswordChecker struct {
	compromised bool
	err         error
	calls       int
}

func (f *fakeCompromisedPasswordChecker) IsCompromised(string) (bool, error) {
	f.calls++
	return f.compromised, f.err
}

type fakeEmailSender struct {
	request mail.SendEmailRequest
	err     error
	calls   int
}

func (f *fakeEmailSender) Execute(_ context.Context, req mail.SendEmailRequest) (*mail.SendEmailResponse, error) {
	f.calls++
	f.request = req
	if f.err != nil {
		return nil, f.err
	}
	return &mail.SendEmailResponse{}, nil
}

type fakeConfigProvider struct {
	cfg config.AppConfig
}

func (f fakeConfigProvider) Get() config.AppConfig {
	return f.cfg
}

type fakeLogEntry struct {
	level string
	msg   string
	args  []any
}

type fakeLogger struct {
	entries []fakeLogEntry
}

func (l *fakeLogger) record(level, msg string, args ...any) {
	l.entries = append(l.entries, fakeLogEntry{
		level: level,
		msg:   msg,
		args:  append([]any(nil), args...),
	})
}

func (l *fakeLogger) Debug(msg string, args ...any) { l.record("debug", msg, args...) }
func (l *fakeLogger) Info(msg string, args ...any)  { l.record("info", msg, args...) }
func (l *fakeLogger) Warn(msg string, args ...any)  { l.record("warn", msg, args...) }
func (l *fakeLogger) Error(msg string, args ...any) { l.record("error", msg, args...) }

func (l *fakeLogger) With(_ ...any) ports.Logger {
	return l
}

func (l *fakeLogger) WithContext(context.Context) ports.Logger {
	return l
}

func (l *fakeLogger) containsArg(value string) bool {
	for _, entry := range l.entries {
		for _, arg := range entry.args {
			if s, ok := arg.(string); ok && s == value {
				return true
			}
		}
	}
	return false
}

type registrationFixture struct {
	usecase     *RegistrationBeginUsecase
	uowProvider *fakeUnitOfWorkProvider
	users       *fakeAppUserRepository
	credentials *fakeAppUserCredentialRepository
	cache       *fakePendingRegistrationCache
	hasher      *fakePasswordHasher
	checker     *fakeCompromisedPasswordChecker
	emailSender *fakeEmailSender
	logger      *fakeLogger
}

func newRegistrationFixture() *registrationFixture {
	users := &fakeAppUserRepository{}
	credentials := &fakeAppUserCredentialRepository{}
	uowProvider := &fakeUnitOfWorkProvider{
		uow: &fakeUnitOfWork{users: users, credentials: credentials},
	}
	cache := &fakePendingRegistrationCache{acquired: true}
	hasher := &fakePasswordHasher{}
	checker := &fakeCompromisedPasswordChecker{}
	emailSender := &fakeEmailSender{}
	logger := &fakeLogger{}

	cfg := config.AppConfig{}
	cfg.Registration.Enable = true
	cfg.Registration.CodeTTL = 5 * time.Minute

	usecase := NewRegistrationBeginUsecase(
		uowProvider,
		cache,
		hasher,
		checker,
		logger,
		emailSender,
		fakeConfigProvider{cfg: cfg},
	)
	usecase.delay = func(context.Context) {}

	return &registrationFixture{
		usecase:     usecase,
		uowProvider: uowProvider,
		users:       users,
		credentials: credentials,
		cache:       cache,
		hasher:      hasher,
		checker:     checker,
		emailSender: emailSender,
		logger:      logger,
	}
}

func validRegistrationRequest() RegistrationBeginRequest {
	return RegistrationBeginRequest{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "Abcdef1!",
	}
}

func TestRegistrationBeginSuccess(t *testing.T) {
	f := newRegistrationFixture()
	f.credentials.err = repository.ErrEntityNotFound

	response, err := f.usecase.Execute(context.Background(), validRegistrationRequest())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if response.Username != "alice" {
		t.Errorf("username = %q, want alice", response.Username)
	}

	if f.uowProvider.newCalls != 1 || f.uowProvider.beginCalls != 0 {
		t.Errorf("uow calls: new=%d begin=%d, want new=1 begin=0", f.uowProvider.newCalls, f.uowProvider.beginCalls)
	}
	if f.cache.setCalls != 1 {
		t.Errorf("cache SetNX calls = %d, want 1", f.cache.setCalls)
	}
	if f.cache.existsCalls != 0 {
		t.Errorf("cache Exists calls = %d, want 0", f.cache.existsCalls)
	}
	if f.cache.key != "alice" {
		t.Errorf("cache key = %q, want alice", f.cache.key)
	}
	if f.cache.ttl != 5*time.Minute {
		t.Errorf("cache ttl = %v, want 5m", f.cache.ttl)
	}
	if f.cache.value.Email.String() != "alice@example.com" {
		t.Errorf("pending email = %q, want alice@example.com", f.cache.value.Email)
	}
	if f.cache.value.PasswordHash == "" {
		t.Error("pending registration does not contain a password hash")
	}
	if f.hasher.hashedPassword != "Abcdef1!" {
		t.Errorf("hasher received %q, want the raw password once", f.hasher.hashedPassword)
	}
	if f.emailSender.calls != 1 {
		t.Fatalf("email calls = %d, want 1", f.emailSender.calls)
	}
	if len(f.emailSender.request.To) != 1 || f.emailSender.request.To[0] != "alice@example.com" {
		t.Errorf("email recipients = %v, want [alice@example.com]", f.emailSender.request.To)
	}
	if !strings.Contains(f.emailSender.request.Body, f.cache.value.Code.String()) {
		t.Error("email body does not contain the stored confirmation code")
	}
	if f.logger.containsArg("alice") || f.logger.containsArg("alice@example.com") {
		t.Error("logs contain plain personal data")
	}
}

func TestRegistrationBeginExistingCredential(t *testing.T) {
	f := newRegistrationFixture()
	const userGUID = "11111111-1111-1111-1111-111111111111"
	f.credentials.credential = &entity.AppUserCredential{
		AppUserGUID: valueobject.GUID(userGUID),
	}

	response, err := f.usecase.Execute(context.Background(), validRegistrationRequest())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if response.Username != "alice" {
		t.Errorf("username = %q, want alice", response.Username)
	}
	if f.cache.setCalls != 0 {
		t.Errorf("cache SetNX calls = %d, want 0", f.cache.setCalls)
	}
	if f.emailSender.calls != 0 {
		t.Errorf("email calls = %d, want 0", f.emailSender.calls)
	}
	if f.logger.containsArg("alice") || f.logger.containsArg("alice@example.com") {
		t.Error("logs contain plain personal data")
	}
	if !f.logger.containsArg(userGUID) {
		t.Error("logs do not contain the user guid")
	}
}

func TestRegistrationBeginCodeAlreadySent(t *testing.T) {
	f := newRegistrationFixture()
	f.cache.acquired = false

	_, err := f.usecase.Execute(context.Background(), validRegistrationRequest())
	if !errors.Is(err, ErrCodeAlreadySent) {
		t.Fatalf("error = %v, want ErrCodeAlreadySent", err)
	}
	if f.emailSender.calls != 0 {
		t.Errorf("email calls = %d, want 0", f.emailSender.calls)
	}
}

func TestRegistrationBeginValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		request RegistrationBeginRequest
		setup   func(*registrationFixture)
		wantErr error
	}{
		{
			name:    "registration disabled",
			request: validRegistrationRequest(),
			setup: func(f *registrationFixture) {
				f.usecase.config.Registration.Enable = false
			},
			wantErr: ErrRegistrationDisabled,
		},
		{
			name: "invalid email",
			request: RegistrationBeginRequest{
				Username: "alice",
				Email:    "not-an-email",
				Password: "Abcdef1!",
			},
			wantErr: valueobject.ErrInvalidEmail,
		},
		{
			name: "invalid username",
			request: RegistrationBeginRequest{
				Username: "a!",
				Email:    "alice@example.com",
				Password: "Abcdef1!",
			},
			wantErr: valueobject.ErrInvalidUsername,
		},
		{
			name: "weak password",
			request: RegistrationBeginRequest{
				Username: "alice",
				Email:    "alice@example.com",
				Password: "weak",
			},
			wantErr: valueobject.ErrWeakPassword,
		},
		{
			name:    "compromised password",
			request: validRegistrationRequest(),
			setup: func(f *registrationFixture) {
				f.checker.compromised = true
			},
			wantErr: valueobject.ErrCompromisedPassword,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRegistrationFixture()
			if tt.setup != nil {
				tt.setup(f)
			}

			_, err := f.usecase.Execute(context.Background(), tt.request)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if f.cache.setCalls != 0 {
				t.Errorf("cache SetNX calls = %d, want 0", f.cache.setCalls)
			}
			if f.emailSender.calls != 0 {
				t.Errorf("email calls = %d, want 0", f.emailSender.calls)
			}
		})
	}
}

func TestRegistrationBeginDependencyErrors(t *testing.T) {
	sentinel := errors.New("dependency failure")

	tests := []struct {
		name       string
		setup      func(*registrationFixture)
		wantErr    error
		wantCache  int
		wantEmail  int
		wantNewUow int
	}{
		{
			name: "compromised password checker",
			setup: func(f *registrationFixture) {
				f.checker.err = sentinel
			},
			wantErr: sentinel,
		},
		{
			name: "unit of work",
			setup: func(f *registrationFixture) {
				f.uowProvider.err = sentinel
			},
			wantErr:    sentinel,
			wantNewUow: 1,
		},
		{
			name: "username availability",
			setup: func(f *registrationFixture) {
				f.users.err = sentinel
			},
			wantErr:    sentinel,
			wantNewUow: 1,
		},
		{
			name: "credential lookup",
			setup: func(f *registrationFixture) {
				f.credentials.err = sentinel
			},
			wantErr:    sentinel,
			wantNewUow: 1,
		},
		{
			name: "cache set",
			setup: func(f *registrationFixture) {
				f.cache.setErr = sentinel
			},
			wantErr:    sentinel,
			wantCache:  1,
			wantNewUow: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRegistrationFixture()
			tt.setup(f)

			_, err := f.usecase.Execute(context.Background(), validRegistrationRequest())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if f.cache.setCalls != tt.wantCache {
				t.Errorf("cache SetNX calls = %d, want %d", f.cache.setCalls, tt.wantCache)
			}
			if f.emailSender.calls != tt.wantEmail {
				t.Errorf("email calls = %d, want %d", f.emailSender.calls, tt.wantEmail)
			}
			if f.uowProvider.newCalls != tt.wantNewUow {
				t.Errorf("uow New calls = %d, want %d", f.uowProvider.newCalls, tt.wantNewUow)
			}
		})
	}
}

func TestRegistrationBeginEmailFailureCleansUp(t *testing.T) {
	sendErr := errors.New("smtp unavailable")
	deleteErr := errors.New("cache unavailable")

	tests := []struct {
		name      string
		deleteErr error
		wantErr   error
	}{
		{
			name:    "mail fails",
			wantErr: sendErr,
		},
		{
			name:      "mail and cache cleanup fail",
			deleteErr: deleteErr,
			wantErr:   deleteErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRegistrationFixture()
			f.emailSender.err = sendErr
			f.cache.deleteErr = tt.deleteErr

			_, err := f.usecase.Execute(context.Background(), validRegistrationRequest())
			if !errors.Is(err, sendErr) {
				t.Errorf("error = %v, want wrapped %v", err, sendErr)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want wrapped %v", err, tt.wantErr)
			}
			if f.cache.deleteCalls != 1 {
				t.Errorf("cache Delete calls = %d, want 1", f.cache.deleteCalls)
			}
			if f.cache.deleteKey != "alice" {
				t.Errorf("cache delete key = %q, want alice", f.cache.deleteKey)
			}
		})
	}
}

func TestRegistrationBeginStopsOnCanceledContext(t *testing.T) {
	f := newRegistrationFixture()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := f.usecase.Execute(ctx, validRegistrationRequest())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if f.uowProvider.newCalls != 0 || f.cache.setCalls != 0 || f.emailSender.calls != 0 {
		t.Error("canceled request performed side effects")
	}
}

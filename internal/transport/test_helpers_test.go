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
	"sync"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	usecaseauth "github.com/ReallyWeirdCat/brainiac/pkg/domain/app/usecase/auth"
)

type capturedLog struct {
	level string
	msg   string
	args  []any
}

type captureLogger struct {
	mu      sync.Mutex
	entries []capturedLog
}

func (l *captureLogger) record(level, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, capturedLog{
		level: level,
		msg:   msg,
		args:  append([]any(nil), args...),
	})
}

func (l *captureLogger) Debug(msg string, args ...any) { l.record("debug", msg, args...) }
func (l *captureLogger) Info(msg string, args ...any)  { l.record("info", msg, args...) }
func (l *captureLogger) Warn(msg string, args ...any)  { l.record("warn", msg, args...) }
func (l *captureLogger) Error(msg string, args ...any) { l.record("error", msg, args...) }

func (l *captureLogger) With(_ ...any) ports.Logger {
	return l
}

func (l *captureLogger) WithContext(_ context.Context) ports.Logger {
	return l
}

func (l *captureLogger) find(msg string) []capturedLog {
	l.mu.Lock()
	defer l.mu.Unlock()

	var found []capturedLog
	for _, entry := range l.entries {
		if entry.msg == msg {
			found = append(found, entry)
		}
	}
	return found
}

func logArg(args []any, key string) (any, bool) {
	for i := 0; i+1 < len(args); i += 2 {
		if args[i] == key {
			return args[i+1], true
		}
	}
	return nil, false
}

type fakeRegistrationBeginUsecase struct {
	calls      int
	gotRequest usecaseauth.RegistrationBeginRequest
	response   *usecaseauth.RegistrationBeginResponse
	err        error
}

func (f *fakeRegistrationBeginUsecase) Execute(_ context.Context, req usecaseauth.RegistrationBeginRequest) (*usecaseauth.RegistrationBeginResponse, error) {
	f.calls++
	f.gotRequest = req
	return f.response, f.err
}

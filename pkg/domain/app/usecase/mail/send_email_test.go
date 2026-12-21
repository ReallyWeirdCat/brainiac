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

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	stdmail "net/mail"
	"strings"
	"testing"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
)

type recordingMailer struct {
	from  string
	to    []string
	msg   []byte
	calls int
	err   error
}

func (m *recordingMailer) Send(_ context.Context, from string, to []string, msg []byte) error {
	m.calls++
	m.from = from
	m.to = append([]string(nil), to...)
	m.msg = append([]byte(nil), msg...)
	return m.err
}

type emailTestConfigProvider struct {
	cfg config.AppConfig
}

func (p emailTestConfigProvider) Get() config.AppConfig {
	return p.cfg
}

func newSendEmailFixture(from string) (*SendEmailUsecase, *recordingMailer) {
	cfg := config.AppConfig{}
	cfg.SMTP.From = from

	mailer := &recordingMailer{}
	return NewSendEmailUsecase(emailTestConfigProvider{cfg: cfg}, mailer), mailer
}

func TestSendEmailValidation(t *testing.T) {
	tests := []struct {
		name    string
		from    string
		request SendEmailRequest
		wantErr error
	}{
		{
			name: "no recipients",
			from: "sender@example.com",
			request: SendEmailRequest{
				Subject: "Hello",
				Body:    "Body",
			},
			wantErr: ErrNoRecipients,
		},
		{
			name: "empty recipient",
			from: "sender@example.com",
			request: SendEmailRequest{
				To:      []string{""},
				Subject: "Hello",
				Body:    "Body",
			},
			wantErr: ErrInvalidRecipient,
		},
		{
			name: "invalid recipient",
			from: "sender@example.com",
			request: SendEmailRequest{
				To:      []string{"not-an-address"},
				Subject: "Hello",
				Body:    "Body",
			},
			wantErr: ErrInvalidRecipient,
		},
		{
			name: "recipient with line break",
			from: "sender@example.com",
			request: SendEmailRequest{
				To:      []string{"recipient@example.com\r\nBcc: attacker@example.com"},
				Subject: "Hello",
				Body:    "Body",
			},
			wantErr: ErrInvalidRecipient,
		},
		{
			name: "empty subject",
			from: "sender@example.com",
			request: SendEmailRequest{
				To:   []string{"recipient@example.com"},
				Body: "Body",
			},
			wantErr: ErrEmptySubject,
		},
		{
			name: "subject with line break",
			from: "sender@example.com",
			request: SendEmailRequest{
				To:      []string{"recipient@example.com"},
				Subject: "Hello\r\nBcc: attacker@example.com",
				Body:    "Body",
			},
			wantErr: ErrInvalidSubject,
		},
		{
			name: "empty body",
			from: "sender@example.com",
			request: SendEmailRequest{
				To:      []string{"recipient@example.com"},
				Subject: "Hello",
			},
			wantErr: ErrEmptyBody,
		},
		{
			name: "sender not set",
			from: "",
			request: SendEmailRequest{
				To:      []string{"recipient@example.com"},
				Subject: "Hello",
				Body:    "Body",
			},
			wantErr: ErrSenderNotSet,
		},
		{
			name: "invalid config sender",
			from: "not-an-address",
			request: SendEmailRequest{
				To:      []string{"recipient@example.com"},
				Subject: "Hello",
				Body:    "Body",
			},
			wantErr: ErrInvalidSender,
		},
		{
			name: "invalid explicit sender",
			from: "sender@example.com",
			request: SendEmailRequest{
				From:    "not-an-address",
				To:      []string{"recipient@example.com"},
				Subject: "Hello",
				Body:    "Body",
			},
			wantErr: ErrInvalidSender,
		},
		{
			name: "explicit sender with line break",
			from: "sender@example.com",
			request: SendEmailRequest{
				From:    "sender@example.com\r\nBcc: attacker@example.com",
				To:      []string{"recipient@example.com"},
				Subject: "Hello",
				Body:    "Body",
			},
			wantErr: ErrInvalidSender,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usecase, mailer := newSendEmailFixture(tt.from)

			_, err := usecase.Execute(context.Background(), tt.request)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if mailer.calls != 0 {
				t.Errorf("mailer calls = %d, want 0", mailer.calls)
			}
		})
	}
}

func TestSendEmailSuccess(t *testing.T) {
	tests := []struct {
		name             string
		configFrom       string
		request          SendEmailRequest
		wantEnvelopeFrom string
		wantEnvelopeTo   []string
		wantHeaderFrom   stdmail.Address
		wantHeaderTo     []stdmail.Address
		wantSubject      string
		wantContentType  string
		wantDecodedBody  string
	}{
		{
			name:       "plain text with config sender",
			configFrom: "sender@example.com",
			request: SendEmailRequest{
				To:      []string{"recipient@example.com"},
				Subject: "Hello",
				Body:    "Hello, world!",
			},
			wantEnvelopeFrom: "sender@example.com",
			wantEnvelopeTo:   []string{"recipient@example.com"},
			wantHeaderFrom:   stdmail.Address{Address: "sender@example.com"},
			wantHeaderTo:     []stdmail.Address{{Address: "recipient@example.com"}},
			wantSubject:      "Hello",
			wantContentType:  "text/plain; charset=utf-8",
			wantDecodedBody:  "Hello, world!",
		},
		{
			name:       "display names, explicit sender, unicode subject, HTML",
			configFrom: "config@example.com",
			request: SendEmailRequest{
				From:    "Brainiac <sender@example.com>",
				To:      []string{"Alice <alice@example.com>"},
				Subject: "Привет, мир",
				Body:    "Тело письма",
				IsHTML:  true,
			},
			wantEnvelopeFrom: "sender@example.com",
			wantEnvelopeTo:   []string{"alice@example.com"},
			wantHeaderFrom:   stdmail.Address{Name: "Brainiac", Address: "sender@example.com"},
			wantHeaderTo:     []stdmail.Address{{Name: "Alice", Address: "alice@example.com"}},
			wantSubject:      "Привет, мир",
			wantContentType:  "text/html; charset=utf-8",
			wantDecodedBody:  "Тело письма",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usecase, mailer := newSendEmailFixture(tt.configFrom)

			_, err := usecase.Execute(context.Background(), tt.request)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if mailer.calls != 1 {
				t.Fatalf("mailer calls = %d, want 1", mailer.calls)
			}
			if mailer.from != tt.wantEnvelopeFrom {
				t.Errorf("envelope from = %q, want %q", mailer.from, tt.wantEnvelopeFrom)
			}
			if len(mailer.to) != len(tt.wantEnvelopeTo) {
				t.Fatalf("envelope to = %v, want %v", mailer.to, tt.wantEnvelopeTo)
			}
			for i := range tt.wantEnvelopeTo {
				if mailer.to[i] != tt.wantEnvelopeTo[i] {
					t.Errorf("envelope to[%d] = %q, want %q", i, mailer.to[i], tt.wantEnvelopeTo[i])
				}
			}

			message, err := stdmail.ReadMessage(bytes.NewReader(mailer.msg))
			if err != nil {
				t.Fatalf("parse message: %v", err)
			}

			checkAddress := func(header string, want stdmail.Address) {
				t.Helper()
				addresses, err := stdmail.ParseAddressList(message.Header.Get(header))
				if err != nil {
					t.Fatalf("parse %s header: %v", header, err)
				}
				if len(addresses) != 1 {
					t.Fatalf("%s header has %d addresses, want 1", header, len(addresses))
				}
				if addresses[0].Name != want.Name || addresses[0].Address != want.Address {
					t.Errorf("%s header = %+v, want %+v", header, addresses[0], want)
				}
			}
			checkAddress("From", tt.wantHeaderFrom)
			for i, want := range tt.wantHeaderTo {
				addresses, err := stdmail.ParseAddressList(message.Header.Get("To"))
				if err != nil {
					t.Fatalf("parse To header: %v", err)
				}
				if len(addresses) != len(tt.wantHeaderTo) {
					t.Fatalf("To header has %d addresses, want %d", len(addresses), len(tt.wantHeaderTo))
				}
				if addresses[i].Name != want.Name || addresses[i].Address != want.Address {
					t.Errorf("To header address = %+v, want %+v", addresses[i], want)
				}
			}

			subject, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
			if err != nil {
				t.Fatalf("decode subject: %v", err)
			}
			if subject != tt.wantSubject {
				t.Errorf("subject = %q, want %q", subject, tt.wantSubject)
			}
			if message.Header.Get("Date") == "" {
				t.Error("Date header is missing")
			}
			messageID := message.Header.Get("Message-ID")
			if !strings.HasPrefix(messageID, "<") || !strings.HasSuffix(messageID, ">") {
				t.Errorf("Message-ID = %q, want angle-bracket form", messageID)
			}
			if got := message.Header.Get("Content-Type"); got != tt.wantContentType {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantContentType)
			}
			if got := message.Header.Get("Content-Transfer-Encoding"); got != "quoted-printable" {
				t.Errorf("Content-Transfer-Encoding = %q, want quoted-printable", got)
			}

			body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
			if err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if string(body) != tt.wantDecodedBody {
				t.Errorf("body = %q, want %q", string(body), tt.wantDecodedBody)
			}
		})
	}
}

func TestSendEmailMailerError(t *testing.T) {
	usecase, mailer := newSendEmailFixture("sender@example.com")
	sendErr := errors.New("smtp unavailable")
	mailer.err = sendErr

	_, err := usecase.Execute(context.Background(), SendEmailRequest{
		To:      []string{"recipient@example.com"},
		Subject: "Hello",
		Body:    "Body",
	})
	if !errors.Is(err, sendErr) {
		t.Fatalf("error = %v, want wrapped %v", err, sendErr)
	}
}

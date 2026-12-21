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
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	stdmail "net/mail"
	"strings"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
)

type SendEmailUsecase struct {
	config config.AppConfig
	mailer ports.Mailer
}

func NewSendEmailUsecase(config config.AppConfigProvider, mailer ports.Mailer) *SendEmailUsecase {
	return &SendEmailUsecase{config: config.Get(), mailer: mailer}
}

func (s *SendEmailUsecase) Execute(ctx context.Context, req SendEmailRequest) (*SendEmailResponse, error) {
	if len(req.To) == 0 {
		return nil, ErrNoRecipients
	}
	if req.Subject == "" {
		return nil, ErrEmptySubject
	}
	if strings.ContainsAny(req.Subject, "\r\n") {
		return nil, ErrInvalidSubject
	}
	if req.Body == "" {
		return nil, ErrEmptyBody
	}

	fromRaw := req.From
	if fromRaw == "" {
		fromRaw = s.config.SMTP.From
	}
	if fromRaw == "" {
		return nil, ErrSenderNotSet
	}
	if strings.ContainsAny(fromRaw, "\r\n") {
		return nil, ErrInvalidSender
	}
	from, err := stdmail.ParseAddress(fromRaw)
	if err != nil {
		return nil, ErrInvalidSender.FromError(err)
	}

	envelopeTo := make([]string, 0, len(req.To))
	headerTo := make([]string, 0, len(req.To))
	for _, raw := range req.To {
		if strings.ContainsAny(raw, "\r\n") {
			return nil, ErrInvalidRecipient
		}
		recipient, err := stdmail.ParseAddress(raw)
		if err != nil {
			return nil, ErrInvalidRecipient.FromError(err)
		}
		envelopeTo = append(envelopeTo, recipient.Address)
		headerTo = append(headerTo, recipient.String())
	}

	messageID, err := newMessageID(from.Address)
	if err != nil {
		return nil, fmt.Errorf("generate message id: %w", err)
	}

	var headers strings.Builder
	headers.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	headers.WriteString("From: " + from.String() + "\r\n")
	headers.WriteString("To: " + strings.Join(headerTo, ", ") + "\r\n")
	headers.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", req.Subject) + "\r\n")
	headers.WriteString("Message-ID: " + messageID + "\r\n")
	headers.WriteString("MIME-Version: 1.0\r\n")
	if req.IsHTML {
		headers.WriteString("Content-Type: text/html; charset=utf-8\r\n")
	} else {
		headers.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	}
	headers.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
	headers.WriteString("\r\n")

	var encodedBody bytes.Buffer
	writer := quotedprintable.NewWriter(&encodedBody)
	if _, err := writer.Write([]byte(req.Body)); err != nil {
		return nil, fmt.Errorf("encode email body: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("encode email body: %w", err)
	}

	msg := []byte(headers.String() + encodedBody.String())
	if err := s.mailer.Send(ctx, from.Address, envelopeTo, msg); err != nil {
		return nil, fmt.Errorf("failed to send email: %w", err)
	}

	return &SendEmailResponse{}, nil
}

func newMessageID(fromAddress string) (string, error) {
	domain := "localhost"
	if at := strings.LastIndex(fromAddress, "@"); at >= 0 && at+1 < len(fromAddress) {
		domain = fromAddress[at+1:]
	}

	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return "<" + hex.EncodeToString(raw[:]) + "@" + domain + ">", nil
}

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

package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
)

const (
	totpPeriodSeconds = 30
	totpCodeDigits    = 6
	totpSkewSteps     = 1
	totpSecretBytes   = 40
)

type totpProvider struct{}

var _ ports.TOTPProvider = &totpProvider{}

func NewTOTPProvider() ports.TOTPProvider {
	return &totpProvider{}
}

func (p *totpProvider) Validate(secret, code string) (time.Time, bool, error) {
	return validateTOTPAt(secret, code, time.Now())
}

func (p *totpProvider) GenerateSecret() (string, error) {
	raw := make([]byte, totpSecretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate TOTP secret: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

func (p *totpProvider) ProvisioningURI(issuer, account, secret string) string {
	label := issuer + ":" + account
	query := url.Values{}
	query.Set("secret", secret)
	query.Set("issuer", issuer)
	query.Set("algorithm", "SHA1")
	query.Set("digits", fmt.Sprintf("%d", totpCodeDigits))
	query.Set("period", fmt.Sprintf("%d", totpPeriodSeconds))

	uri := url.URL{
		Scheme:   "otpauth",
		Host:     "totp",
		Path:     "/" + label,
		RawQuery: query.Encode(),
	}
	return uri.String()
}

func validateTOTPAt(secret, code string, now time.Time) (time.Time, bool, error) {
	if len(code) != totpCodeDigits {
		return time.Time{}, false, nil
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return time.Time{}, false, nil
		}
	}

	secret = strings.ToUpper(strings.TrimSpace(secret))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		key, err = base32.StdEncoding.DecodeString(secret)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("decode TOTP secret: %w", err)
		}
	}

	counter := uint64(now.Unix()) / totpPeriodSeconds
	for offset := -totpSkewSteps; offset <= totpSkewSteps; offset++ {
		if offset < 0 && counter < uint64(-offset) {
			continue
		}
		candidate := counter
		if offset < 0 {
			candidate -= uint64(-offset)
		} else {
			candidate += uint64(offset)
		}

		expected := hotpCode(key, candidate)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return time.Unix(int64(candidate*totpPeriodSeconds), 0).UTC(), true, nil
		}
	}
	return time.Time{}, false, nil
}

func hotpCode(secret []byte, counter uint64) string {
	var counterBytes [8]byte
	binary.BigEndian.PutUint64(counterBytes[:], counter)

	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(counterBytes[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	binaryCode := (int(sum[offset])&0x7f)<<24 |
		int(sum[offset+1])<<16 |
		int(sum[offset+2])<<8 |
		int(sum[offset+3])
	code := binaryCode % 1_000_000
	return fmt.Sprintf("%06d", code)
}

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
	"io"
	"net/http"
)

const maxJSONBodyBytes int64 = 1 << 20

// decodeJSON reads exactly one JSON object from the request body. Unknown
// fields, trailing data and oversized bodies are rejected.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return decodeRequestError(err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return &clientError{
				status:  http.StatusBadRequest,
				code:    "invalid_request",
				message: "request body must contain a single JSON object",
			}
		}
		return decodeRequestError(err)
	}
	return nil
}

func decodeRequestError(err error) error {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return &clientError{
			status:  http.StatusRequestEntityTooLarge,
			code:    "payload_too_large",
			message: "request body is too large",
			err:     err,
		}
	}
	if errors.Is(err, io.EOF) {
		return &clientError{
			status:  http.StatusBadRequest,
			code:    "invalid_request",
			message: "request body is required",
			err:     err,
		}
	}
	return &clientError{
		status:  http.StatusBadRequest,
		code:    "invalid_request",
		message: "request body is invalid",
		err:     err,
	}
}

// writeJSON marshals the value before writing the status so that encoding
// failures do not produce a partial response.
func writeJSON(w http.ResponseWriter, status int, value any) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	body = append(body, '\n')

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}

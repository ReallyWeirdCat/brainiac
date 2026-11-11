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

// Package storage contains object-store adapters. DiskStore writes to a local
// directory behind the ports.ObjectStore contract so an S3/Garage backend can
// be dropped in later. It also implements ports.UrlSigner with short-lived
// HMAC-signed URLs.
package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
)

var (
	ErrBaseURLNotConfigured = errors.New("storage base URL is not configured")
	ErrSigningNotConfigured = errors.New("storage URL signing is not configured")
	ErrInvalidSignature     = errors.New("invalid storage URL signature")
	ErrExpiredSignature     = errors.New("storage URL signature has expired")
	ErrObjectTooLarge       = errors.New("object exceeds maximum allowed size")
)

// DiskStore stores files under a local root directory.
type DiskStore struct {
	root          string
	baseURL       string
	signingSecret []byte
	maxObjectSize int64
}

var _ ports.ObjectStore = (*DiskStore)(nil)
var _ ports.UrlSigner = (*DiskStore)(nil)

func NewDiskStore(cfg config.AppConfigProvider) ports.ObjectStore {
	c := cfg.Get().Storage
	maxObjectSize := c.MaxObjectSize
	if maxObjectSize <= 0 {
		maxObjectSize = config.DefaultStorageMaxObjectSize
	}
	return &DiskStore{
		root:          c.Root,
		baseURL:       strings.TrimRight(c.BaseURL, "/"),
		signingSecret: []byte(c.SigningSecret),
		maxObjectSize: maxObjectSize,
	}
}

// MaxObjectSize returns the hard limit applied to a single object.
func (d *DiskStore) MaxObjectSize() int64 {
	if d.maxObjectSize <= 0 {
		return config.DefaultStorageMaxObjectSize
	}
	return d.maxObjectSize
}

// Put writes the reader to key atomically (temp file + fsync + rename).
func (d *DiskStore) Put(ctx context.Context, key string, r io.Reader, size int64, _ string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	clean, err := safeKey(key)
	if err != nil {
		return "", err
	}

	maxSize := d.MaxObjectSize()
	if size > maxSize {
		return "", ErrObjectTooLarge
	}

	dst := filepath.Join(d.root, filepath.FromSlash(clean))
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}

	// Create the temp file in the destination directory so the final rename is
	// atomic and stays on the same filesystem.
	tmp, err := os.CreateTemp(dir, ".brainiac-put-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	written, err := io.Copy(tmp, io.LimitReader(r, maxSize))
	if err != nil {
		tmp.Close()
		return "", err
	}

	// LimitReader silently stops at maxSize, so probe one extra byte to
	// distinguish an object of exactly maxSize from an oversized one.
	if written == maxSize {
		var extra [1]byte
		n, readErr := r.Read(extra[:])
		if n > 0 {
			tmp.Close()
			return "", ErrObjectTooLarge
		}
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			tmp.Close()
			return "", readErr
		}
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return "", err
	}
	return clean, nil
}

func (d *DiskStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	clean, err := safeKey(key)
	if err != nil {
		return nil, err
	}
	return os.Open(filepath.Join(d.root, filepath.FromSlash(clean)))
}

func (d *DiskStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	clean, err := safeKey(key)
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(d.root, filepath.FromSlash(clean)))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// PublicURL returns an unsigned URL for a key. It does not make the file
// accessible by itself; the serving layer must expose the configured base URL.
func (d *DiskStore) PublicURL(ctx context.Context, key string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	clean, err := safeKey(key)
	if err != nil {
		return "", err
	}
	return d.objectURL(clean)
}

// SignedURL returns a time-limited URL for downloading a key. The URL carries
// an expiry timestamp and an HMAC signature over the method, key, expiry and
// content type (empty for downloads).
func (d *DiskStore) SignedURL(ctx context.Context, key string, expiry time.Duration) (string, error) {
	return d.signedURL(ctx, http.MethodGet, key, "", expiry)
}

// UploadURL returns a time-limited URL for uploading a key with the given
// content type. It is signed for PUT and the content type is part of both the
// signature and the query string.
func (d *DiskStore) UploadURL(ctx context.Context, key, contentType string, expiry time.Duration) (string, error) {
	return d.signedURL(ctx, http.MethodPut, key, contentType, expiry)
}

func (d *DiskStore) signedURL(ctx context.Context, method, key, contentType string, expiry time.Duration) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if expiry <= 0 {
		return "", errors.New("storage URL expiry must be positive")
	}
	if len(d.signingSecret) == 0 {
		return "", ErrSigningNotConfigured
	}

	clean, err := safeKey(key)
	if err != nil {
		return "", err
	}
	objectURL, err := d.objectURL(clean)
	if err != nil {
		return "", err
	}

	expires := time.Now().Add(expiry).Unix()
	query := url.Values{}
	query.Set("expires", strconv.FormatInt(expires, 10))
	query.Set("signature", d.sign(method, clean, contentType, expires))
	if contentType != "" {
		query.Set("content_type", contentType)
	}
	return objectURL + "?" + query.Encode(), nil
}

// VerifySignedURL validates a URL produced by SignedURL or UploadURL.
// contentType must be the exact value used when the URL was signed; for a
// download it is empty.
func (d *DiskStore) VerifySignedURL(ctx context.Context, method, key, contentType, signature string, expires int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(d.signingSecret) == 0 {
		return ErrSigningNotConfigured
	}
	if method == "" || signature == "" {
		return ErrInvalidSignature
	}

	clean, err := safeKey(key)
	if err != nil {
		return err
	}

	expected := d.sign(method, clean, contentType, expires)
	provided, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return ErrInvalidSignature
	}
	expectedBytes, err := base64.RawURLEncoding.DecodeString(expected)
	if err != nil {
		return ErrInvalidSignature
	}
	if !hmac.Equal(provided, expectedBytes) {
		return ErrInvalidSignature
	}
	if expires <= time.Now().Unix() {
		return ErrExpiredSignature
	}
	return nil
}

func (d *DiskStore) objectURL(cleanKey string) (string, error) {
	if d.baseURL == "" {
		return "", ErrBaseURLNotConfigured
	}
	return strings.TrimRight(d.baseURL, "/") + "/" + escapeKey(cleanKey), nil
}

func (d *DiskStore) sign(method, key, contentType string, expires int64) string {
	mac := hmac.New(sha256.New, d.signingSecret)
	_, _ = fmt.Fprintf(mac, "%s\n%s\n%d\n%s", strings.ToUpper(method), key, expires, contentType)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func escapeKey(key string) string {
	parts := strings.Split(key, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// safeKey rejects empty, NUL, absolute, and path-traversal keys, then returns a
// normalized relative key.
func safeKey(key string) (string, error) {
	if key == "" || strings.ContainsRune(key, 0) {
		return "", errors.New("invalid storage key")
	}
	if path.IsAbs(key) || strings.Contains(key, "..") {
		return "", fmt.Errorf("invalid storage key %q", key)
	}
	clean := path.Clean(strings.ReplaceAll(key, "\\", "/"))
	if clean == "." || clean == "/" {
		return "", fmt.Errorf("invalid storage key %q", key)
	}
	return clean, nil
}

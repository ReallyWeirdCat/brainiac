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
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
)

const (
	tempFilePrefix         = ".brainiac-put-"
	maxKeyLength           = 1024
	maxKeyDepth            = 32
	maxKeySegmentLength    = 255
	minSigningSecretLength = 32
	maxSignedURLExpiry     = 24 * time.Hour
	signingDomain          = "brainiac-storage-url-v1"
)

var (
	ErrInvalidRoot           = errors.New("storage root must be a non-empty absolute path")
	ErrInvalidKey            = errors.New("invalid storage key")
	ErrObjectNotFound        = errors.New("storage object not found")
	ErrInvalidObject         = errors.New("storage key does not refer to a regular file")
	ErrStorageIO             = errors.New("storage I/O error")
	ErrBaseURLNotConfigured  = errors.New("storage base URL is not configured")
	ErrSigningNotConfigured  = errors.New("storage URL signing is not configured")
	ErrSigningSecretTooShort = errors.New("storage signing secret is too short")
	ErrExpiryTooLong         = errors.New("storage URL expiry is too long")
	ErrInvalidSignature      = errors.New("invalid storage URL signature")
	ErrExpiredSignature      = errors.New("storage URL signature has expired")
	ErrObjectTooLarge        = errors.New("object exceeds maximum allowed size")
	ErrStorageQuotaExceeded  = errors.New("storage total quota exceeded")
	ErrSizeMismatch          = errors.New("object size does not match declared size")
	ErrSizeRequired          = errors.New("object size is required")
)

var signatureEncoding = base64.RawURLEncoding.Strict()

// DiskStore stores files under a local root directory.
type DiskStore struct {
	root          string
	baseURL       string
	signingSecret []byte
	maxObjectSize int64
	maxTotalSize  int64
	usedBytes     int64
	reservedBytes int64
	mu            sync.Mutex
}

var _ ports.ObjectStore = (*DiskStore)(nil)
var _ ports.UrlSigner = (*DiskStore)(nil)

func NewDiskStore(cfg config.AppConfigProvider) (ports.ObjectStore, error) {
	c := cfg.Get().Storage
	root, err := absoluteRoot(c.Root)
	if err != nil {
		return nil, err
	}
	maxObjectSize := c.MaxObjectSize
	if maxObjectSize <= 0 {
		maxObjectSize = config.DefaultStorageMaxObjectSize
	}
	maxTotalSize := c.MaxTotalSize
	if maxTotalSize <= 0 {
		maxTotalSize = config.DefaultStorageMaxTotalSize
	}
	if c.SigningSecret != "" && len(c.SigningSecret) < minSigningSecretLength {
		return nil, ErrSigningSecretTooShort
	}
	if err := cleanupStaleTempFiles(root); err != nil {
		return nil, err
	}
	usedBytes, err := storageUsage(root)
	if err != nil {
		return nil, err
	}
	return &DiskStore{
		root:          root,
		baseURL:       strings.TrimRight(c.BaseURL, "/"),
		signingSecret: []byte(c.SigningSecret),
		maxObjectSize: maxObjectSize,
		maxTotalSize:  maxTotalSize,
		usedBytes:     usedBytes,
	}, nil
}

func storageUsage(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if strings.HasPrefix(entry.Name(), tempFilePrefix) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, ErrStorageIO
	}
	return total, nil
}

// cleanupStaleTempFiles removes temp files left behind by a crash. Active
// uploads are short-lived; a full day is a conservative cutoff.
func cleanupStaleTempFiles(root string) error {
	cutoff := time.Now().Add(-24 * time.Hour)
	err := filepath.WalkDir(root, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), tempFilePrefix) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(cutoff) {
			return nil
		}
		if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	})
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return ErrStorageIO
	}
	return nil
}

func absoluteRoot(root string) (string, error) {
	if root == "" || strings.ContainsRune(root, 0) || !filepath.IsAbs(root) {
		return "", ErrInvalidRoot
	}
	return filepath.Clean(root), nil
}

// MaxObjectSize returns the hard limit applied to a single object.
func (d *DiskStore) MaxObjectSize() int64 {
	if d.maxObjectSize <= 0 {
		return config.DefaultStorageMaxObjectSize
	}
	return d.maxObjectSize
}

// MaxTotalSize returns the hard limit applied to all objects in the root.
func (d *DiskStore) MaxTotalSize() int64 {
	if d.maxTotalSize <= 0 {
		return config.DefaultStorageMaxTotalSize
	}
	return d.maxTotalSize
}

// Put writes the reader to key atomically (temp file + fsync + rename).
// Objects larger than MaxObjectSize are rejected with ErrObjectTooLarge.
// Quota is reserved before the unlocked body read and reconciled under the
// mutex only for the final rename.
func (d *DiskStore) Put(ctx context.Context, key string, r io.Reader, size int64, _ string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	clean, err := safeKey(key)
	if err != nil {
		return "", err
	}
	if size < 0 {
		return "", ErrSizeRequired
	}

	maxSize := d.MaxObjectSize()
	if size > maxSize {
		return "", ErrObjectTooLarge
	}

	dst := filepath.Join(d.root, filepath.FromSlash(clean))
	maxTotalSize := d.MaxTotalSize()

	d.mu.Lock()
	oldSize := int64(0)
	if info, err := os.Lstat(dst); err == nil {
		if !info.Mode().IsRegular() {
			d.mu.Unlock()
			return "", ErrInvalidObject
		}
		oldSize = info.Size()
	} else if !os.IsNotExist(err) {
		d.mu.Unlock()
		return "", ErrStorageIO
	}

	reserve := size
	if d.usedBytes+d.reservedBytes-oldSize+reserve > maxTotalSize {
		d.mu.Unlock()
		return "", ErrStorageQuotaExceeded
	}
	d.reservedBytes += reserve
	d.mu.Unlock()

	reservedReleased := false
	releaseReservation := func() {
		if reservedReleased {
			return
		}
		d.mu.Lock()
		d.reservedBytes -= reserve
		if d.reservedBytes < 0 {
			d.reservedBytes = 0
		}
		d.mu.Unlock()
		reservedReleased = true
	}
	defer releaseReservation()

	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", ErrStorageIO
	}

	// Create the temp file in the destination directory so the final rename is
	// atomic and stays on the same filesystem.
	tmp, err := os.CreateTemp(dir, tempFilePrefix+"*")
	if err != nil {
		return "", ErrStorageIO
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	reader := contextReader{ctx: ctx, r: r}
	limit := maxSize
	if size < maxSize {
		// Read one extra byte to detect a body that exceeds its declared size.
		limit = size + 1
	}

	written, err := io.Copy(tmp, io.LimitReader(reader, limit))
	if err != nil {
		tmp.Close()
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		return "", ErrStorageIO
	}

	if size != written {
		tmp.Close()
		return "", ErrSizeMismatch
	}

	// LimitReader silently stops at maxSize, so probe one extra byte to
	// distinguish an object of exactly maxSize from an oversized one.
	if written == maxSize {
		var extra [1]byte
		n, readErr := io.ReadFull(reader, extra[:])
		if n > 0 {
			tmp.Close()
			return "", ErrObjectTooLarge
		}
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			tmp.Close()
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			return "", ErrStorageIO
		}
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", ErrStorageIO
	}
	if err := tmp.Close(); err != nil {
		return "", ErrStorageIO
	}

	// Reconcile the reservation and current destination under the lock. The
	// body read and fsync above deliberately happen without the lock.
	d.mu.Lock()
	reservedReleased = true
	d.reservedBytes -= reserve
	if d.reservedBytes < 0 {
		d.reservedBytes = 0
	}

	currentOldSize := int64(0)
	if info, err := os.Lstat(dst); err == nil {
		if !info.Mode().IsRegular() {
			d.mu.Unlock()
			return "", ErrInvalidObject
		}
		currentOldSize = info.Size()
	} else if !os.IsNotExist(err) {
		d.mu.Unlock()
		return "", ErrStorageIO
	}

	if d.usedBytes+d.reservedBytes-currentOldSize+written > maxTotalSize {
		d.mu.Unlock()
		return "", ErrStorageQuotaExceeded
	}
	if err := os.Rename(tmpName, dst); err != nil {
		d.mu.Unlock()
		return "", ErrStorageIO
	}
	d.usedBytes += written - currentOldSize
	if d.usedBytes < 0 {
		d.usedBytes = 0
	}
	d.mu.Unlock()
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

	fullPath := filepath.Join(d.root, filepath.FromSlash(clean))
	info, err := os.Lstat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrObjectNotFound
		}
		return nil, ErrStorageIO
	}
	if !info.Mode().IsRegular() {
		return nil, ErrInvalidObject
	}

	f, err := os.Open(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrObjectNotFound
		}
		return nil, ErrStorageIO
	}
	return f, nil
}

func (d *DiskStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	clean, err := safeKey(key)
	if err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	fullPath := filepath.Join(d.root, filepath.FromSlash(clean))
	info, err := os.Lstat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return ErrStorageIO
	}
	if !info.Mode().IsRegular() {
		return ErrInvalidObject
	}
	if err := os.Remove(fullPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return ErrStorageIO
	}
	d.usedBytes -= info.Size()
	if d.usedBytes < 0 {
		d.usedBytes = 0
	}
	return nil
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
	if expiry > maxSignedURLExpiry {
		return "", ErrExpiryTooLong
	}
	if len(d.signingSecret) == 0 {
		return "", ErrSigningNotConfigured
	}
	if len(d.signingSecret) < minSigningSecretLength {
		return "", ErrSigningSecretTooShort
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
	if len(d.signingSecret) < minSigningSecretLength {
		return ErrSigningSecretTooShort
	}
	if method == "" || signature == "" {
		return ErrInvalidSignature
	}
	if strings.ContainsAny(signature, "\r\n") {
		return ErrInvalidSignature
	}

	now := time.Now().Unix()

	clean, err := safeKey(key)
	if err != nil {
		return err
	}

	expected := d.sign(method, clean, contentType, expires)
	provided, err := signatureEncoding.DecodeString(signature)
	if err != nil {
		return ErrInvalidSignature
	}
	expectedBytes, err := signatureEncoding.DecodeString(expected)
	if err != nil {
		return ErrInvalidSignature
	}
	if !hmac.Equal(provided, expectedBytes) {
		return ErrInvalidSignature
	}
	if expires <= now {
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
	writeSigningField(mac, signingDomain)
	writeSigningField(mac, strings.ToUpper(method))
	writeSigningField(mac, key)
	writeSigningField(mac, strconv.FormatInt(expires, 10))
	writeSigningField(mac, contentType)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func writeSigningField(w io.Writer, value string) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = w.Write(length[:])
	_, _ = io.WriteString(w, value)
}

func escapeKey(key string) string {
	parts := strings.Split(key, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// safeKey requires a canonical relative key and applies length/depth limits.
// It rejects path traversal, NUL, backslashes, absolute paths, and reserved
// temp-file names.
func safeKey(key string) (string, error) {
	if key == "" || len(key) > maxKeyLength || strings.ContainsRune(key, 0) {
		return "", fmt.Errorf("%w: empty, too long, or contains NUL", ErrInvalidKey)
	}
	if strings.ContainsRune(key, '\\') || path.IsAbs(key) {
		return "", fmt.Errorf("%w: absolute path or backslash", ErrInvalidKey)
	}
	clean := path.Clean(key)
	if clean != key {
		return "", fmt.Errorf("%w: key is not canonical", ErrInvalidKey)
	}

	parts := strings.Split(clean, "/")
	if len(parts) > maxKeyDepth {
		return "", fmt.Errorf("%w: key is too deep", ErrInvalidKey)
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || len(part) > maxKeySegmentLength {
			return "", fmt.Errorf("%w: invalid segment", ErrInvalidKey)
		}
		if strings.HasPrefix(part, tempFilePrefix) {
			return "", fmt.Errorf("%w: reserved temp-file name", ErrInvalidKey)
		}
	}
	if len(parts[0]) == 2 && parts[0][1] == ':' {
		return "", fmt.Errorf("%w: invalid key", ErrInvalidKey)
	}
	return clean, nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

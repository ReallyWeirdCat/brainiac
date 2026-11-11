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

package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ReallyWeirdCat/brainiac/pkg/domain/app/ports"
	"github.com/ReallyWeirdCat/brainiac/pkg/domain/config"
)

func TestDiskStorePutGetDelete(t *testing.T) {
	store := &DiskStore{root: t.TempDir()}
	ctx := context.Background()

	key, err := store.Put(ctx, "dir/file.txt", strings.NewReader("hello"), 5, "text/plain")
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if key != "dir/file.txt" {
		t.Errorf("key = %q, want %q", key, "dir/file.txt")
	}

	rc, err := store.Get(ctx, "dir/file.txt")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("data = %q, want %q", data, "hello")
	}

	if err := store.Delete(ctx, "dir/file.txt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Delete(ctx, "dir/file.txt"); err != nil {
		t.Fatalf("second Delete should be a no-op: %v", err)
	}
}

func TestDiskStoreMaxObjectSize(t *testing.T) {
	ctx := context.Background()
	store := &DiskStore{root: t.TempDir(), maxObjectSize: 4}

	if got := store.MaxObjectSize(); got != 4 {
		t.Fatalf("MaxObjectSize = %d, want 4", got)
	}

	if _, err := store.Put(ctx, "small.txt", strings.NewReader("1234"), 4, "text/plain"); err != nil {
		t.Fatalf("Put at limit: %v", err)
	}

	if _, err := store.Put(ctx, "too-big.txt", strings.NewReader("12345"), 5, "text/plain"); !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("Put with oversized declared size = %v, want ErrObjectTooLarge", err)
	}
	if _, err := store.Put(ctx, "unknown-size.txt", strings.NewReader("12345"), -1, "text/plain"); !errors.Is(err, ErrSizeRequired) {
		t.Fatalf("Put with missing size = %v, want ErrSizeRequired", err)
	}

	if _, err := store.Get(ctx, "too-big.txt"); !errors.Is(err, ErrObjectNotFound) {
		t.Errorf("oversized object should not exist, Get = %v", err)
	}
	if _, err := store.Get(ctx, "unknown-size.txt"); !errors.Is(err, ErrObjectNotFound) {
		t.Errorf("object without declared size should not exist, Get = %v", err)
	}

	if got := (&DiskStore{}).MaxObjectSize(); got != config.DefaultStorageMaxObjectSize {
		t.Errorf("default MaxObjectSize = %d, want %d", got, config.DefaultStorageMaxObjectSize)
	}
}

func TestDiskStoreEnforcesDeclaredSize(t *testing.T) {
	ctx := context.Background()
	store := &DiskStore{root: t.TempDir(), maxObjectSize: 10}

	cases := []struct {
		name string
		body string
		size int64
		want error
	}{
		{name: "exact", body: "abc", size: 3},
		{name: "short", body: "ab", size: 3, want: ErrSizeMismatch},
		{name: "long", body: "abcd", size: 3, want: ErrSizeMismatch},
		{name: "missing size", body: "abc", size: -1, want: ErrSizeRequired},
		{name: "over limit", body: "abc", size: 11, want: ErrObjectTooLarge},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key := "file-" + tc.name
			_, err := store.Put(ctx, key, strings.NewReader(tc.body), tc.size, "text/plain")
			if !errors.Is(err, tc.want) {
				t.Fatalf("Put error = %v, want %v", err, tc.want)
			}
			if tc.want == nil {
				if _, err := store.Get(ctx, key); err != nil {
					t.Fatalf("Get after successful Put: %v", err)
				}
				return
			}
			if _, err := store.Get(ctx, key); !errors.Is(err, ErrObjectNotFound) {
				t.Errorf("object should not exist after %v, Get = %v", tc.want, err)
			}
		})
	}
}

func TestDiskStoreRejectsNonRegularObjects(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "directory"), 0o750); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	store := &DiskStore{root: root}

	if _, err := store.Get(ctx, "directory"); !errors.Is(err, ErrInvalidObject) {
		t.Errorf("Get directory = %v, want ErrInvalidObject", err)
	}
	if err := store.Delete(ctx, "directory"); !errors.Is(err, ErrInvalidObject) {
		t.Errorf("Delete directory = %v, want ErrInvalidObject", err)
	}
	if err := os.Symlink(filepath.Join(root, "directory"), filepath.Join(root, "link")); err == nil {
		if _, err := store.Get(ctx, "link"); !errors.Is(err, ErrInvalidObject) {
			t.Errorf("Get symlink = %v, want ErrInvalidObject", err)
		}
	}
}

func TestDiskStoreReturnsSanitizedErrors(t *testing.T) {
	ctx := context.Background()
	store := &DiskStore{root: t.TempDir()}

	if _, err := store.Get(ctx, "missing.txt"); !errors.Is(err, ErrObjectNotFound) {
		t.Errorf("Get missing = %v, want ErrObjectNotFound", err)
	}
	if strings.Contains(storeErrorString(store, ctx), store.root) {
		t.Error("storage error exposed the root path")
	}
}

func storeErrorString(store *DiskStore, ctx context.Context) string {
	_, err := store.Get(ctx, "missing.txt")
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestDiskStoreTotalQuota(t *testing.T) {
	ctx := context.Background()
	store := &DiskStore{root: t.TempDir(), maxObjectSize: 10, maxTotalSize: 10}

	if got := store.MaxTotalSize(); got != 10 {
		t.Fatalf("MaxTotalSize = %d, want 10", got)
	}
	if _, err := store.Put(ctx, "first", strings.NewReader("aaaaaa"), 6, "text/plain"); err != nil {
		t.Fatalf("first Put: %v", err)
	}
	if _, err := store.Put(ctx, "second", strings.NewReader("bbbbb"), 5, "text/plain"); !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatalf("Put over total quota = %v, want ErrStorageQuotaExceeded", err)
	}
	if _, err := store.Get(ctx, "second"); !errors.Is(err, ErrObjectNotFound) {
		t.Errorf("quota-rejected object should not exist, Get = %v", err)
	}

	// Overwriting the same key does not consume additional quota.
	if _, err := store.Put(ctx, "first", strings.NewReader("AAAAAA"), 6, "text/plain"); err != nil {
		t.Fatalf("overwrite Put: %v", err)
	}

	if err := store.Delete(ctx, "first"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Put(ctx, "third", strings.NewReader("cccccccccc"), 10, "text/plain"); err != nil {
		t.Fatalf("Put after Delete: %v", err)
	}
	if _, err := store.Put(ctx, "fourth", strings.NewReader("d"), 1, "text/plain"); !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatalf("Put over total quota after Delete = %v, want ErrStorageQuotaExceeded", err)
	}
}

func TestNewDiskStoreCountsExistingUsage(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "existing"), []byte("hello"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg := config.AppConfig{}
	cfg.Storage.Root = root
	cfg.Storage.MaxTotalSize = 10
	store, err := NewDiskStore(staticTestConfig{cfg: cfg})
	if err != nil {
		t.Fatalf("NewDiskStore: %v", err)
	}
	disk := store.(*DiskStore)
	if disk.usedBytes != 5 {
		t.Fatalf("usedBytes = %d, want 5", disk.usedBytes)
	}
	if _, err := disk.Put(context.Background(), "new", strings.NewReader("123456"), 6, "text/plain"); !errors.Is(err, ErrStorageQuotaExceeded) {
		t.Fatalf("Put over existing usage = %v, want ErrStorageQuotaExceeded", err)
	}
}

func TestDiskStoreUploadDoesNotHoldLockDuringRead(t *testing.T) {
	ctx := context.Background()
	store := &DiskStore{root: t.TempDir(), maxObjectSize: 10, maxTotalSize: 100}
	reader := &blockingReader{
		started: make(chan struct{}),
		release: make(chan struct{}),
		data:    []byte("hello"),
	}

	uploadDone := make(chan error, 1)
	go func() {
		_, err := store.Put(ctx, "blocked", reader, 5, "application/octet-stream")
		uploadDone <- err
	}()

	select {
	case <-reader.started:
	case <-time.After(time.Second):
		t.Fatal("upload did not start reading")
	}

	otherDone := make(chan error, 1)
	go func() {
		_, err := store.Put(ctx, "other", strings.NewReader("x"), 1, "text/plain")
		otherDone <- err
	}()
	select {
	case err := <-otherDone:
		if err != nil {
			t.Fatalf("concurrent Put: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("concurrent Put was blocked by an in-progress upload")
	}

	close(reader.release)
	select {
	case err := <-uploadDone:
		if err != nil {
			t.Fatalf("blocked Put: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked upload did not finish")
	}
}

type blockingReader struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	data    []byte
}

func (r *blockingReader) Read(p []byte) (int, error) {
	r.once.Do(func() { close(r.started) })
	<-r.release
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestDiskStoreURLSigner(t *testing.T) {
	ctx := context.Background()
	store := &DiskStore{
		root:          t.TempDir(),
		baseURL:       "https://cdn.example/files/",
		signingSecret: []byte("0123456789abcdef0123456789abcdef"),
	}

	publicURL, err := store.PublicURL(ctx, "dir/file name.txt")
	if err != nil {
		t.Fatalf("PublicURL: %v", err)
	}
	if want := "https://cdn.example/files/dir/file%20name.txt"; publicURL != want {
		t.Errorf("PublicURL = %q, want %q", publicURL, want)
	}

	signedURL, err := store.SignedURL(ctx, "dir/file.txt", time.Minute)
	if err != nil {
		t.Fatalf("SignedURL: %v", err)
	}
	signature, expires := parseSignedURL(t, signedURL)
	if err := store.VerifySignedURL(ctx, http.MethodGet, "dir/file.txt", "", signature, expires); err != nil {
		t.Fatalf("VerifySignedURL: %v", err)
	}
	if err := store.VerifySignedURL(ctx, http.MethodGet, "dir/other.txt", "", signature, expires); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("VerifySignedURL with different key = %v, want ErrInvalidSignature", err)
	}
	if err := store.VerifySignedURL(ctx, http.MethodPut, "dir/file.txt", "", signature, expires); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("VerifySignedURL with different method = %v, want ErrInvalidSignature", err)
	}

	uploadURL, err := store.UploadURL(ctx, "dir/file.txt", "text/plain", time.Minute)
	if err != nil {
		t.Fatalf("UploadURL: %v", err)
	}
	uploadSignature, uploadExpires := parseSignedURL(t, uploadURL)
	parsedUpload, err := url.Parse(uploadURL)
	if err != nil {
		t.Fatalf("parse upload URL: %v", err)
	}
	if got := parsedUpload.Query().Get("content_type"); got != "text/plain" {
		t.Errorf("content_type = %q, want %q", got, "text/plain")
	}
	if err := store.VerifySignedURL(ctx, http.MethodPut, "dir/file.txt", "text/plain", uploadSignature, uploadExpires); err != nil {
		t.Fatalf("VerifySignedURL upload: %v", err)
	}
	if err := store.VerifySignedURL(ctx, http.MethodPut, "dir/file.txt", "text/html", uploadSignature, uploadExpires); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("VerifySignedURL with different content type = %v, want ErrInvalidSignature", err)
	}

	expiredExpires := time.Now().Add(-time.Minute).Unix()
	expiredSignature := store.sign(http.MethodGet, "dir/file.txt", "", expiredExpires)
	if err := store.VerifySignedURL(ctx, http.MethodGet, "dir/file.txt", "", expiredSignature, expiredExpires); !errors.Is(err, ErrExpiredSignature) {
		t.Errorf("VerifySignedURL expired = %v, want ErrExpiredSignature", err)
	}

	// A URL minted before the cap was lowered must remain verifiable if its
	// signature is valid and it has not expired.
	farExpires := time.Now().Add(maxSignedURLExpiry + time.Hour).Unix()
	farSignature := store.sign(http.MethodGet, "dir/file.txt", "", farExpires)
	if err := store.VerifySignedURL(ctx, http.MethodGet, "dir/file.txt", "", farSignature, farExpires); err != nil {
		t.Errorf("VerifySignedURL far-future valid signature = %v, want nil", err)
	}
}

func TestDiskStoreURLSignerValidation(t *testing.T) {
	ctx := context.Background()
	store := &DiskStore{
		root:          t.TempDir(),
		baseURL:       "https://cdn.example",
		signingSecret: []byte("0123456789abcdef0123456789abcdef"),
	}

	if _, err := store.SignedURL(ctx, "file.txt", maxSignedURLExpiry+time.Second); !errors.Is(err, ErrExpiryTooLong) {
		t.Errorf("SignedURL with too-long expiry = %v, want ErrExpiryTooLong", err)
	}

	shortStore := &DiskStore{baseURL: "https://cdn.example", signingSecret: []byte("short")}
	if _, err := shortStore.SignedURL(ctx, "file.txt", time.Minute); !errors.Is(err, ErrSigningSecretTooShort) {
		t.Errorf("SignedURL with short secret = %v, want ErrSigningSecretTooShort", err)
	}

	// Strict base64 must reject a signature with non-zero padding bits.
	signature, expires := parseSignedURL(t, mustSign(t, store, "file.txt"))
	if err := store.VerifySignedURL(ctx, http.MethodGet, "file.txt", "", signature+"A", expires); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("VerifySignedURL with malformed signature = %v, want ErrInvalidSignature", err)
	}
	if err := store.VerifySignedURL(ctx, http.MethodGet, "file.txt", "", signature+"\r\n", expires); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("VerifySignedURL with CRLF signature = %v, want ErrInvalidSignature", err)
	}
}

func mustSign(t *testing.T, store *DiskStore, key string) string {
	t.Helper()
	raw, err := store.SignedURL(context.Background(), key, time.Minute)
	if err != nil {
		t.Fatalf("SignedURL: %v", err)
	}
	return raw
}

func TestDiskStoreURLSignerConfiguration(t *testing.T) {
	ctx := context.Background()

	if _, err := (&DiskStore{}).PublicURL(ctx, "file.txt"); !errors.Is(err, ErrBaseURLNotConfigured) {
		t.Errorf("PublicURL without base URL = %v, want ErrBaseURLNotConfigured", err)
	}
	if _, err := (&DiskStore{baseURL: "https://cdn.example"}).SignedURL(ctx, "file.txt", time.Minute); !errors.Is(err, ErrSigningNotConfigured) {
		t.Errorf("SignedURL without secret = %v, want ErrSigningNotConfigured", err)
	}
	if _, err := (&DiskStore{baseURL: "https://cdn.example", signingSecret: []byte("0123456789abcdef0123456789abcdef")}).SignedURL(ctx, "file.txt", 0); err == nil {
		t.Error("SignedURL with zero expiry expected an error")
	}
}

func TestNewDiskStoreRequiresAbsoluteRoot(t *testing.T) {
	cfg := config.AppConfig{}
	cfg.Storage.Root = "relative/storage"
	if _, err := NewDiskStore(staticTestConfig{cfg: cfg}); !errors.Is(err, ErrInvalidRoot) {
		t.Errorf("NewDiskStore with relative root = %v, want ErrInvalidRoot", err)
	}
	cfg.Storage.Root = ""
	if _, err := NewDiskStore(staticTestConfig{cfg: cfg}); !errors.Is(err, ErrInvalidRoot) {
		t.Errorf("NewDiskStore with empty root = %v, want ErrInvalidRoot", err)
	}
}

func TestNewDiskStoreCleansStaleTempFiles(t *testing.T) {
	root := t.TempDir()
	stale := filepath.Join(root, tempFilePrefix+"stale")
	old := time.Now().Add(-48 * time.Hour)
	if err := os.WriteFile(stale, []byte("partial"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	cfg := config.AppConfig{}
	cfg.Storage.Root = root
	store, err := NewDiskStore(staticTestConfig{cfg: cfg})
	if err != nil {
		t.Fatalf("NewDiskStore: %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale temp file still exists: %v", err)
	}
	if got := store.(*DiskStore).usedBytes; got != 0 {
		t.Errorf("usedBytes = %d, want 0 after cleanup", got)
	}
}

func TestNewDiskStoreRejectsShortSigningSecret(t *testing.T) {
	cfg := config.AppConfig{}
	cfg.Storage.Root = t.TempDir()
	cfg.Storage.SigningSecret = "too-short"
	if _, err := NewDiskStore(staticTestConfig{cfg: cfg}); !errors.Is(err, ErrSigningSecretTooShort) {
		t.Errorf("NewDiskStore with short secret = %v, want ErrSigningSecretTooShort", err)
	}
}

func TestNewDiskStoreURLSignerUsesStorageSecret(t *testing.T) {
	cfg := config.AppConfig{}
	cfg.Storage.Root = t.TempDir()
	cfg.Storage.BaseURL = "https://cdn.example"
	cfg.Storage.SigningSecret = "0123456789abcdef0123456789abcdef"

	store, err := NewDiskStore(staticTestConfig{cfg: cfg})
	if err != nil {
		t.Fatalf("NewDiskStore: %v", err)
	}
	signer, ok := store.(ports.UrlSigner)
	if !ok {
		t.Fatal("NewDiskStore did not return a ports.UrlSigner")
	}
	if _, err := signer.SignedURL(context.Background(), "file.txt", time.Minute); err != nil {
		t.Fatalf("SignedURL with storage signing secret: %v", err)
	}
}

func TestNewDiskStoreURLSignerDoesNotUseJWTSecret(t *testing.T) {
	cfg := config.AppConfig{}
	cfg.Storage.Root = t.TempDir()
	cfg.Storage.BaseURL = "https://cdn.example"
	cfg.Security.JWT.Secret = "0123456789abcdef0123456789abcdef"

	store, err := NewDiskStore(staticTestConfig{cfg: cfg})
	if err != nil {
		t.Fatalf("NewDiskStore: %v", err)
	}
	signer, ok := store.(ports.UrlSigner)
	if !ok {
		t.Fatal("NewDiskStore did not return a ports.UrlSigner")
	}
	if _, err := signer.SignedURL(context.Background(), "file.txt", time.Minute); !errors.Is(err, ErrSigningNotConfigured) {
		t.Fatalf("SignedURL without storage signing secret = %v, want ErrSigningNotConfigured", err)
	}
}

type staticTestConfig struct {
	cfg config.AppConfig
}

func (s staticTestConfig) Get() config.AppConfig {
	return s.cfg
}

func parseSignedURL(t *testing.T, raw string) (string, int64) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse signed URL: %v", err)
	}
	signature := u.Query().Get("signature")
	if signature == "" {
		t.Fatal("signed URL has no signature")
	}
	expires, err := strconv.ParseInt(u.Query().Get("expires"), 10, 64)
	if err != nil {
		t.Fatalf("parse expires: %v", err)
	}
	return signature, expires
}

func TestSafeKey(t *testing.T) {
	for _, key := range []string{"a/b.txt", "a", "file..name.txt"} {
		if _, err := safeKey(key); err != nil {
			t.Errorf("safeKey(%q) unexpected error: %v", key, err)
		}
	}

	invalid := []string{
		"",
		"..",
		"../etc/passwd",
		"a/../../b",
		"/etc/passwd",
		"/a/b.txt",
		"a\x00b",
		`a\b`,
		"a//b",
		"./a",
		"a/",
		".brainiac-put-file",
		"dir/.brainiac-put-file",
		strings.Repeat("a", maxKeySegmentLength+1),
		strings.Repeat("a/", maxKeyDepth) + "a",
		strings.Repeat("a", maxKeyLength+1),
	}
	for _, key := range invalid {
		if _, err := safeKey(key); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("safeKey(%q) = %v, want ErrInvalidKey", key, err)
		}
	}
}

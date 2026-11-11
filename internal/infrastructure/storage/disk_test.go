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
	"strconv"
	"strings"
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
	if _, err := store.Put(ctx, "too-big-unknown.txt", strings.NewReader("12345"), -1, "text/plain"); !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("Put with oversized unknown size = %v, want ErrObjectTooLarge", err)
	}

	if _, err := store.Get(ctx, "too-big.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("oversized object should not exist, Get = %v", err)
	}
	if _, err := store.Get(ctx, "too-big-unknown.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("oversized unknown-size object should not exist, Get = %v", err)
	}

	if got := (&DiskStore{}).MaxObjectSize(); got != config.DefaultStorageMaxObjectSize {
		t.Errorf("default MaxObjectSize = %d, want %d", got, config.DefaultStorageMaxObjectSize)
	}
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
}

func TestDiskStoreURLSignerConfiguration(t *testing.T) {
	ctx := context.Background()

	if _, err := (&DiskStore{}).PublicURL(ctx, "file.txt"); !errors.Is(err, ErrBaseURLNotConfigured) {
		t.Errorf("PublicURL without base URL = %v, want ErrBaseURLNotConfigured", err)
	}
	if _, err := (&DiskStore{baseURL: "https://cdn.example"}).SignedURL(ctx, "file.txt", time.Minute); !errors.Is(err, ErrSigningNotConfigured) {
		t.Errorf("SignedURL without secret = %v, want ErrSigningNotConfigured", err)
	}
	if _, err := (&DiskStore{baseURL: "https://cdn.example", signingSecret: []byte("secret")}).SignedURL(ctx, "file.txt", 0); err == nil {
		t.Error("SignedURL with zero expiry expected an error")
	}
}

func TestNewDiskStoreURLSignerUsesStorageSecret(t *testing.T) {
	cfg := config.AppConfig{}
	cfg.Storage.Root = t.TempDir()
	cfg.Storage.BaseURL = "https://cdn.example"
	cfg.Storage.SigningSecret = "0123456789abcdef0123456789abcdef"

	store := NewDiskStore(staticTestConfig{cfg: cfg})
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

	store := NewDiskStore(staticTestConfig{cfg: cfg})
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
	valid := map[string]string{
		"a/b.txt":     "a/b.txt",
		"dir//file":   "dir/file",
		"back\\slash": "back/slash",
		"./a.txt":     "a.txt",
	}
	for in, want := range valid {
		got, err := safeKey(in)
		if err != nil {
			t.Errorf("safeKey(%q) unexpected error: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("safeKey(%q) = %q, want %q", in, got, want)
		}
	}

	for _, in := range []string{"", "..", "../etc/passwd", "a/../../b", "/etc/passwd", "/a/b.txt", "a\x00b"} {
		if _, err := safeKey(in); err == nil {
			t.Errorf("safeKey(%q) expected error, got nil", in)
		}
	}
}

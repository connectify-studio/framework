package creds

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	spec := Spec{Fields: []Field{
		{Key: "api_user"},
		{Key: "api_key", Secret: true},
	}}
	s, err := Open("namecheap", filepath.Join(dir, "credentials.json"), spec)
	if err != nil {
		t.Fatal(err)
	}
	// Force non-interactive by pointing at a non-TTY file handle.
	s.in = os.NewFile(0, "/dev/null")
	return s
}

func TestSetGetPersists(t *testing.T) {
	s := testStore(t)
	if err := s.Set("api_user", "alice"); err != nil {
		t.Fatal(err)
	}
	// Reopen to confirm it was written to disk.
	s2, err := Open("namecheap", s.path, s.spec)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := s2.Get("api_user"); !ok || v != "alice" {
		t.Errorf("got %q, %v; want alice, true", v, ok)
	}
}

func TestFilePermissions(t *testing.T) {
	s := testStore(t)
	if err := s.Set("api_user", "alice"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("credentials perm = %o, want 600", perm)
	}
}

func TestEnvOverridesFile(t *testing.T) {
	s := testStore(t)
	_ = s.Set("api_user", "fromfile")
	t.Setenv("CS_NAMECHEAP_API_USER", "fromenv")
	if v, _ := s.Get("api_user"); v != "fromenv" {
		t.Errorf("env should win, got %q", v)
	}
}

func TestRequireNonInteractiveError(t *testing.T) {
	s := testStore(t)
	_, err := s.Require("api_key")
	if err == nil {
		t.Fatal("expected error when missing and non-interactive")
	}
	// Message should be actionable: name the env var and config command.
	for _, want := range []string{"CS_NAMECHEAP_API_KEY", "config set"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err.Error(), want)
		}
	}
}

func TestRequireFromEnv(t *testing.T) {
	s := testStore(t)
	t.Setenv("CS_NAMECHEAP_API_KEY", "secret")
	v, err := s.Require("api_key")
	if err != nil || v != "secret" {
		t.Errorf("got %q, %v; want secret, nil", v, err)
	}
}

func TestListMasksSecrets(t *testing.T) {
	s := testStore(t)
	_ = s.Set("api_key", "abcdef123456")
	_ = s.Set("api_user", "alice")
	listed := s.List()
	if listed["api_user"] != "alice" {
		t.Errorf("non-secret should be plain, got %q", listed["api_user"])
	}
	if strings.Contains(listed["api_key"], "abcdef") {
		t.Errorf("secret should be masked, got %q", listed["api_key"])
	}
	if !strings.HasSuffix(listed["api_key"], "3456") {
		t.Errorf("mask should reveal last 4, got %q", listed["api_key"])
	}
}

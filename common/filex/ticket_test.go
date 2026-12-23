package filex

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestTicketIssueAndVerify(t *testing.T) {
	signer, err := NewTicketSigner("test-secret")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	expiresAt := now.Add(time.Hour)
	token, err := signer.Issue("app_123/ledger/20261218/file.xlsx", "app_123", expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := signer.Verify(token, now)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if payload.Path != "app_123/ledger/20261218/file.xlsx" || payload.AppID != "app_123" || payload.ExpiresAt != expiresAt.Unix() {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestTicketRejectsTamperExpiredAndWrongKey(t *testing.T) {
	signer, err := NewTicketSigner("test-secret")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	token, err := signer.Issue("app_123/file/20261218/file.txt", "app_123", now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	tampered := token[:len(token)-1] + "x"
	if strings.HasSuffix(token, "x") {
		tampered = token[:len(token)-1] + "y"
	}
	if _, err := signer.Verify(tampered, now); !errors.Is(err, ErrTicketInvalid) {
		t.Fatalf("tampered err = %v", err)
	}
	if _, err := signer.Verify(token, now.Add(time.Minute)); !errors.Is(err, ErrTicketExpired) {
		t.Fatalf("expired err = %v", err)
	}
	other, err := NewTicketSigner("other-secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Verify(token, now); !errors.Is(err, ErrTicketInvalid) {
		t.Fatalf("wrong key err = %v", err)
	}
	if _, err := NewTicketSigner(""); err == nil {
		t.Fatal("empty secret should fail")
	}
}

func TestResolveStoredPathAndBuildDownloadURL(t *testing.T) {
	root := t.TempDir()
	rel, full, err := ResolveStoredPath(root, "app_1/ledger/20261218/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "app_1/ledger/20261218/a.txt" || full == "" {
		t.Fatalf("rel=%q full=%q", rel, full)
	}
	for _, bad := range []string{"", ".", "..", "../a.txt", "/etc/passwd", `..\a.txt`, "a\x00b"} {
		if _, _, err := ResolveStoredPath(root, bad); err == nil {
			t.Fatalf("ResolveStoredPath(%q) should fail", bad)
		}
	}
	got, err := BuildDownloadURL("", "app_1/file/a.txt", "v1.payload.sig")
	if err != nil || !strings.HasPrefix(got, "/v1/file/download?") || !strings.Contains(got, "ticket=v1.payload.sig") {
		t.Fatalf("url=%q err=%v", got, err)
	}
	got, err = BuildDownloadURL("https://example.com/v1/file/download", "app_1/file/a.txt", "v1.payload.sig")
	if err != nil || !strings.HasPrefix(got, "https://example.com/v1/file/download?") {
		t.Fatalf("absolute url=%q err=%v", got, err)
	}
}

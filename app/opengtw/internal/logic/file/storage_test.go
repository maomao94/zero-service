package file

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveStoredPathRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	rel, full, err := resolveStoredPath(root, "app_1/ledger/20261218/a.txt")
	if err != nil {
		t.Fatalf("resolveStoredPath() error = %v", err)
	}
	if rel != "app_1/ledger/20261218/a.txt" {
		t.Fatalf("rel = %q", rel)
	}
	want := filepath.Join(root, "app_1", "ledger", "20261218", "a.txt")
	if full != want {
		t.Fatalf("full = %q, want %q", full, want)
	}

	for _, bad := range []string{"", ".", "..", "../a.txt", "a/../../b.txt", "/etc/passwd", `..\a.txt`, "a\x00b"} {
		if _, _, err := resolveStoredPath(root, bad); err == nil {
			t.Fatalf("resolveStoredPath(%q) should fail", bad)
		}
	}
}

func TestNormalizeBizType(t *testing.T) {
	got, err := normalizeBizType("")
	if err != nil || got != "file" {
		t.Fatalf("default bizType = %q/%v", got, err)
	}
	got, err = normalizeBizType("point_ledger-1")
	if err != nil || got != "point_ledger-1" {
		t.Fatalf("valid bizType = %q/%v", got, err)
	}
	for _, bad := range []string{"../x", "a/b", "a b", "中文", strings.Repeat("a", 33)} {
		if _, err := normalizeBizType(bad); err == nil {
			t.Fatalf("normalizeBizType(%q) should fail", bad)
		}
	}
}

func TestSafeExtension(t *testing.T) {
	cases := map[string]string{
		"ledger.xlsx":                         ".xlsx",
		"a.CSV":                               ".CSV",
		"noext":                               "",
		"bad.<script>":                        "",
		"verylong." + strings.Repeat("a", 20): "",
	}
	for name, want := range cases {
		if got := safeExtension(name); got != want {
			t.Fatalf("safeExtension(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestBuildDownloadUrl(t *testing.T) {
	got, err := buildDownloadUrl("", "app_1/file/a.txt", "v1.payload.sig")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "/v1/file/download?") || !strings.Contains(got, "ticket=v1.payload.sig") {
		t.Fatalf("url = %q", got)
	}
	got, err = buildDownloadUrl("https://example.com/v1/file/download", "app_1/file/a.txt", "v1.payload.sig")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "https://example.com/v1/file/download?") {
		t.Fatalf("absolute url = %q", got)
	}
}

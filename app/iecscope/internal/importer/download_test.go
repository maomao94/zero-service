package importer

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zero-service/app/iecscope/internal/config"
)

func TestDownloaderSupportsRelativeAndExternalURL(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/file/download" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("ticket") != "ticket-1" {
			http.Error(w, "bad ticket", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("ledger-content"))
	}))
	defer gateway.Close()
	oss := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("signature") != "oss-sign" {
			http.Error(w, "bad signature", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("oss-ledger"))
	}))
	defer oss.Close()

	downloader, err := NewDownloader(config.ImportConfig{
		DownloadBaseUrl:      gateway.URL,
		AllowedDownloadHosts: []string{strings.TrimPrefix(oss.URL, "http://")},
		MaxFileBytes:         1024,
	})
	if err != nil {
		t.Fatalf("NewDownloader: %v", err)
	}
	data, err := downloader.Download(context.Background(), "/v1/file/download?path=a.csv&ticket=ticket-1")
	if err != nil || string(data) != "ledger-content" {
		t.Fatalf("relative download = (%q,%v)", data, err)
	}
	data, err = downloader.Download(context.Background(), oss.URL+"/bucket/ledger.csv?signature=oss-sign")
	if err != nil || string(data) != "oss-ledger" {
		t.Fatalf("external download = (%q,%v)", data, err)
	}
}

func TestDownloaderErrorsDoNotLeakTicket(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/target?ticket=secret-ticket", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	downloader, err := NewDownloader(config.ImportConfig{DownloadBaseUrl: server.URL, MaxFileBytes: 4})
	if err != nil {
		t.Fatalf("NewDownloader: %v", err)
	}
	for _, raw := range []string{
		"/v1/file/download?path=a.csv&ticket=secret-ticket",
		"/redirect?path=a.csv&ticket=secret-ticket",
	} {
		_, err := downloader.Download(context.Background(), raw)
		if err == nil {
			t.Fatalf("Download(%q) error = nil", raw)
		}
		if strings.Contains(err.Error(), "secret-ticket") {
			t.Fatalf("error leaked ticket: %v", err)
		}
	}
	if _, err := downloader.Download(context.Background(), "file:///etc/passwd"); err == nil {
		t.Fatal("file scheme accepted, want error")
	}
	if _, err := downloader.Download(context.Background(), "/v1/file/download?path=a.csv&ticket=secret-ticket"); err == nil {
		t.Fatal("missing route accepted, want error")
	}

	bigServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("12345"))
	}))
	defer bigServer.Close()
	bigDownloader, err := NewDownloader(config.ImportConfig{DownloadBaseUrl: bigServer.URL, MaxFileBytes: 4})
	if err != nil {
		t.Fatalf("NewDownloader big: %v", err)
	}
	if _, err := bigDownloader.Download(context.Background(), "/big"); err == nil || !strings.Contains(err.Error(), "超过大小限制") {
		t.Fatalf("oversize download err = %v", err)
	}
}

func TestDownloaderDownloadToFileStreamsAndCleansTemp(t *testing.T) {
	content := []byte("场站,设备ID,设备名称,机构编码\nS1,D1,设备1,\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write(content)
		case "/big":
			_, _ = w.Write(bytes.Repeat([]byte("a"), len(content)+1))
		case "/empty":
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	downloader, err := NewDownloader(config.ImportConfig{DownloadBaseUrl: server.URL, MaxFileBytes: int64(len(content))})
	if err != nil {
		t.Fatalf("NewDownloader: %v", err)
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "nested", "ledger.csv")
	if err := downloader.DownloadToFile(context.Background(), "/ok?ticket=secret", dest); err != nil {
		t.Fatalf("DownloadToFile ok: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != string(content) {
		t.Fatalf("downloaded file = (%q,%v)", string(got), err)
	}
	entries, err := os.ReadDir(filepath.Dir(dest))
	if err != nil || len(entries) != 1 || entries[0].Name() != "ledger.csv" {
		t.Fatalf("dest dir entries = %v, err=%v", entries, err)
	}

	bigDest := filepath.Join(dir, "big.csv")
	if err := downloader.DownloadToFile(context.Background(), "/big?ticket=secret", bigDest); err == nil || !strings.Contains(err.Error(), "超过大小限制") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("oversize err = %v", err)
	}
	if _, statErr := os.Stat(bigDest); !os.IsNotExist(statErr) {
		t.Fatalf("oversize dest exists or stat err: %v", statErr)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 || entries[0].Name() != "nested" {
		t.Fatalf("unexpected temp files after oversize: %v", entries)
	}

	if err := downloader.DownloadToFile(context.Background(), "/empty", filepath.Join(dir, "empty.csv")); err == nil || !strings.Contains(err.Error(), "台账文件为空") {
		t.Fatalf("empty err = %v", err)
	}
}

func TestDownloaderHostAllowlist(t *testing.T) {
	allowed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer allowed.Close()
	blocked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("bad"))
	}))
	defer blocked.Close()

	downloader, err := NewDownloader(config.ImportConfig{
		DownloadBaseUrl:      allowed.URL,
		AllowedDownloadHosts: []string{strings.TrimPrefix(allowed.URL, "http://")},
		MaxFileBytes:         1024,
	})
	if err != nil {
		t.Fatalf("NewDownloader: %v", err)
	}
	if data, err := downloader.Download(context.Background(), allowed.URL+"/a"); err != nil || string(data) != "ok" {
		t.Fatalf("allowed download = (%q,%v)", data, err)
	}
	if _, err := downloader.Download(context.Background(), blocked.URL+"/a"); err == nil || !strings.Contains(err.Error(), "不在允许范围") {
		t.Fatalf("blocked download err = %v", err)
	}
}

func TestDownloaderRejectsExternalHostWithoutAllowlist(t *testing.T) {
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("gateway"))
	}))
	defer gateway.Close()
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("external"))
	}))
	defer external.Close()

	downloader, err := NewDownloader(config.ImportConfig{DownloadBaseUrl: gateway.URL, MaxFileBytes: 1024})
	if err != nil {
		t.Fatalf("NewDownloader: %v", err)
	}
	if data, err := downloader.Download(context.Background(), "/v1/file/download?ticket=t"); err != nil || string(data) != "gateway" {
		t.Fatalf("gateway download = (%q,%v)", data, err)
	}
	if _, err := downloader.Download(context.Background(), external.URL+"/ledger.csv?ticket=secret"); err == nil || !strings.Contains(err.Error(), "仅允许网关主机") {
		t.Fatalf("external download err = %v", err)
	}
}

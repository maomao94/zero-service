package importer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"zero-service/app/iecscope/internal/config"
	"zero-service/common/netx"
)

func TestDownloaderUsesNetxClientAndRejectsRelativeURL(t *testing.T) {
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("external"))
	}))
	defer external.Close()

	downloader, err := NewDownloader(config.ImportConfig{
		MaxFileBytes:    1024,
		DownloadTimeout: time.Second,
	})
	if err != nil {
		t.Fatalf("NewDownloader: %v", err)
	}
	if _, ok := any(downloader.client).(*netx.Client); !ok {
		t.Fatalf("downloader client = %T, want *netx.Client", downloader.client)
	}
	if _, err := downloader.Download(context.Background(), external.URL+"/bucket/a.csv?signature=s"); err != nil {
		t.Fatalf("external download: %v", err)
	}
	if _, err := downloader.Download(context.Background(), "/v1/file/download?path=a.csv&ticket=t"); err == nil {
		t.Fatal("relative url should be rejected")
	}
}

func TestDownloaderNetxTimeoutAndSizeLimit(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte("slow"))
	}))
	defer slow.Close()
	slowDownloader, err := NewDownloader(config.ImportConfig{
		MaxFileBytes:    1024,
		DownloadTimeout: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewDownloader slow: %v", err)
	}
	if _, err := slowDownloader.Download(context.Background(), slow.URL+"/slow?ticket=secret-timeout"); err == nil {
		t.Fatal("timeout download should fail")
	} else if strings.Contains(err.Error(), "secret-timeout") {
		t.Fatalf("timeout error leaked ticket: %v", err)
	}

	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("12345"))
	}))
	defer big.Close()
	bigDownloader, err := NewDownloader(config.ImportConfig{MaxFileBytes: 4})
	if err != nil {
		t.Fatalf("NewDownloader big: %v", err)
	}
	if _, err := bigDownloader.Download(context.Background(), big.URL+"/big"); err == nil {
		t.Fatal("oversized download should fail")
	}
}

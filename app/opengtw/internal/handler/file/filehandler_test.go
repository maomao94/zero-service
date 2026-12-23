package file

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zero-service/app/opengtw/internal/config"
	"zero-service/app/opengtw/internal/middleware"
	"zero-service/app/opengtw/internal/svc"
	"zero-service/app/opengtw/internal/types"
	"zero-service/common/filex"
	"zero-service/third_party/extproto"
)

type testEnvelope[T any] struct {
	Code      int    `json:"code"`
	Msg       string `json:"msg"`
	Data      T      `json:"data"`
	Timestamp int64  `json:"timestamp"`
}

func newFileTestContext(t *testing.T, maxSize int64) (*svc.ServiceContext, string) {
	t.Helper()
	root := t.TempDir()
	var cfg config.Config
	cfg.File.RootPath = root
	cfg.File.MaxSize = maxSize
	cfg.File.TicketTTL = 60
	cfg.File.DownloadUrl = "/v1/file/download"
	cfg.JwtAuth.AccessSecret = "test-jwt-secret"
	return &svc.ServiceContext{Config: cfg}, root
}

func buildMultipartUpload(t *testing.T, fileName, content string, fields ...[2]string) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	for _, field := range fields {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, writer.FormDataContentType()
}

func doUploadRequest(t *testing.T, svcCtx *svc.ServiceContext, appID, body, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/file/upload", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if appID != "" {
		req = req.WithContext(middleware.WithAppID(req.Context(), appID))
	}
	rec := httptest.NewRecorder()
	FileUploadHandler(svcCtx)(rec, req)
	return rec
}

func decodeEnvelope[T any](t *testing.T, rec *httptest.ResponseRecorder) testEnvelope[T] {
	t.Helper()
	var envelope testEnvelope[T]
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope %q: %v", rec.Body.String(), err)
	}
	return envelope
}

func TestFileUploadAndDownloadWithTicket(t *testing.T) {
	svcCtx, root := newFileTestContext(t, 1<<20)
	body, contentType := buildMultipartUpload(t, "点表台账.xlsx", "ledger-content", [2]string{"bizType", "point_ledger"})
	rec := doUploadRequest(t, svcCtx, "app_abc123", body.String(), contentType)
	envelope := decodeEnvelope[types.FileUploadReply](t, rec)
	if envelope.Code != 0 {
		t.Fatalf("upload code = %d, msg = %s", envelope.Code, envelope.Msg)
	}
	reply := envelope.Data
	if reply.Name != "点表台账.xlsx" || reply.BizType != "point_ledger" || reply.Size != int64(len("ledger-content")) {
		t.Fatalf("unexpected upload reply: %+v", reply)
	}
	if !strings.HasPrefix(reply.Path, "app_abc123/point_ledger/") || !strings.HasSuffix(reply.Path, ".xlsx") {
		t.Fatalf("unexpected path: %q", reply.Path)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(reply.Path))); err != nil {
		t.Fatalf("uploaded file missing: %v", err)
	}
	if !strings.Contains(reply.Url, "/v1/file/download?") || !strings.Contains(reply.Url, "ticket=") {
		t.Fatalf("download url = %q", reply.Url)
	}

	// 下载接口不依赖 Basic，只需有效票据。
	downloadReq := httptest.NewRequest(http.MethodGet, reply.Url, nil)
	downloadRec := httptest.NewRecorder()
	FileDownloadHandler(svcCtx)(downloadRec, downloadReq)
	if downloadRec.Code != http.StatusOK {
		t.Fatalf("download status = %d, body = %s", downloadRec.Code, downloadRec.Body.String())
	}
	if downloadRec.Body.String() != "ledger-content" {
		t.Fatalf("download body = %q", downloadRec.Body.String())
	}
}

func doDownloadUrlRequest(t *testing.T, svcCtx *svc.ServiceContext, appID, path string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(types.FileDownloadUrlRequest{Path: path, Timestamp: time.Now().UnixMilli(), Nonce: "test-nonce"})
	req := httptest.NewRequest(http.MethodPost, "/v1/file/download-url", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if appID != "" {
		req = req.WithContext(middleware.WithAppID(req.Context(), appID))
	}
	rec := httptest.NewRecorder()
	FileDownloadUrlHandler(svcCtx)(rec, req)
	return rec
}

func doBatchDownloadUrlRequest(t *testing.T, svcCtx *svc.ServiceContext, appID string, paths []string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(types.FileDownloadUrlBatchRequest{Paths: paths, Timestamp: time.Now().UnixMilli(), Nonce: "test-nonce"})
	req := httptest.NewRequest(http.MethodPost, "/v1/file/download-url/batch", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if appID != "" {
		req = req.WithContext(middleware.WithAppID(req.Context(), appID))
	}
	rec := httptest.NewRecorder()
	FileDownloadUrlBatchHandler(svcCtx)(rec, req)
	return rec
}

func TestFileDownloadUrlBatch(t *testing.T) {
	svcCtx, root := newFileTestContext(t, 1<<20)
	appID := "app_abc123"
	paths := []string{
		appID + "/file/20261222/a.png",
		appID + "/file/20261222/b.jpg",
		appID + "/file/20261222/missing.png",
		"app_other/file/a.png",
		"",
	}
	for _, p := range paths[:2] {
		fullPath := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte(filepath.Base(p)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	rec := doBatchDownloadUrlRequest(t, svcCtx, appID, paths)
	envelope := decodeEnvelope[types.FileDownloadUrlBatchReply](t, rec)
	if envelope.Code != 0 {
		t.Fatalf("code = %d, msg = %s", envelope.Code, envelope.Msg)
	}
	if len(envelope.Data.Items) != len(paths) {
		t.Fatalf("items len = %d, want %d", len(envelope.Data.Items), len(paths))
	}
	for i, rawPath := range paths {
		if envelope.Data.Items[i].Path != rawPath {
			t.Fatalf("item[%d].path = %q, want %q", i, envelope.Data.Items[i].Path, rawPath)
		}
	}
	if envelope.Data.Items[0].Code != 0 || envelope.Data.Items[1].Code != 0 {
		t.Fatalf("expected first two items ok: %+v", envelope.Data.Items[:2])
	}
	if envelope.Data.Items[0].Url == "" || envelope.Data.Items[0].ExpiresAt == "" {
		t.Fatalf("item[0] missing url/expiresAt: %+v", envelope.Data.Items[0])
	}
	if envelope.Data.Items[0].ExpiresAt != envelope.Data.Items[1].ExpiresAt {
		t.Fatalf("batch items should share expiresAt: %q vs %q", envelope.Data.Items[0].ExpiresAt, envelope.Data.Items[1].ExpiresAt)
	}
	if envelope.Data.Items[2].Code != int(extproto.Code__1_00_FILE_NOT_FOUND) {
		t.Fatalf("missing item code = %d, msg = %s", envelope.Data.Items[2].Code, envelope.Data.Items[2].Msg)
	}
	if envelope.Data.Items[3].Code != int(extproto.Code__1_00_UNAUTHORIZED) {
		t.Fatalf("other app item code = %d, msg = %s", envelope.Data.Items[3].Code, envelope.Data.Items[3].Msg)
	}
	if envelope.Data.Items[4].Code != int(extproto.Code__1_00_PARAM_MISSING) {
		t.Fatalf("empty path item code = %d, msg = %s", envelope.Data.Items[4].Code, envelope.Data.Items[4].Msg)
	}

	downloadReq := httptest.NewRequest(http.MethodGet, envelope.Data.Items[0].Url, nil)
	downloadRec := httptest.NewRecorder()
	FileDownloadHandler(svcCtx)(downloadRec, downloadReq)
	if downloadRec.Code != http.StatusOK || downloadRec.Body.String() != "a.png" {
		t.Fatalf("download status = %d, body = %q", downloadRec.Code, downloadRec.Body.String())
	}
}

func TestFileDownloadUrlBatchErrors(t *testing.T) {
	svcCtx, _ := newFileTestContext(t, 1<<20)
	t.Run("empty paths", func(t *testing.T) {
		rec := doBatchDownloadUrlRequest(t, svcCtx, "app_abc123", []string{})
		if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_PARAM_MISSING) {
			t.Fatalf("code = %d", got)
		}
	})
	t.Run("missing app", func(t *testing.T) {
		rec := doBatchDownloadUrlRequest(t, svcCtx, "", []string{"app_abc123/file/a.png"})
		if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_UNAUTHORIZED) {
			t.Fatalf("code = %d", got)
		}
	})
	t.Run("too many paths", func(t *testing.T) {
		paths := make([]string, 101)
		for i := range paths {
			paths[i] = "app_abc123/file/a.png"
		}
		rec := doBatchDownloadUrlRequest(t, svcCtx, "app_abc123", paths)
		if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_PARAM_INVALID) {
			t.Fatalf("code = %d", got)
		}
	})
}

func TestFileDownloadUrlRequiresAppScopeAndExistingFile(t *testing.T) {
	svcCtx, root := newFileTestContext(t, 1<<20)
	appID := "app_abc123"
	relPath := appID + "/file/20261221/task-error.xlsx"

	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte("error-content"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 应用可申请自身目录内文件，并用返回的临时下载地址直接下载。
	rec := doDownloadUrlRequest(t, svcCtx, appID, relPath)
	envelope := decodeEnvelope[types.FileDownloadUrlReply](t, rec)
	if envelope.Code != 0 {
		t.Fatalf("code = %d, msg = %s", envelope.Code, envelope.Msg)
	}
	if envelope.Data.Path != relPath || !strings.Contains(envelope.Data.Url, "/v1/file/download?") || !strings.Contains(envelope.Data.Url, "ticket=") || envelope.Data.ExpiresAt == "" {
		t.Fatalf("reply = %+v", envelope.Data)
	}
	downloadReq := httptest.NewRequest(http.MethodGet, envelope.Data.Url, nil)
	downloadRec := httptest.NewRecorder()
	FileDownloadHandler(svcCtx)(downloadRec, downloadReq)
	if downloadRec.Code != http.StatusOK || downloadRec.Body.String() != "error-content" {
		t.Fatalf("download status = %d, body = %q", downloadRec.Code, downloadRec.Body.String())
	}

	cases := []struct {
		name  string
		appID string
		path  string
		code  extproto.Code
	}{
		{"missing app", "", relPath, extproto.Code__1_00_UNAUTHORIZED},
		{"empty path", appID, "", extproto.Code__1_00_PARAM_MISSING},
		{"other app path", appID, "app_other/file/a.txt", extproto.Code__1_00_UNAUTHORIZED},
		{"traversal", appID, appID + "/../app_other/a.txt", extproto.Code__1_00_UNAUTHORIZED},
		{"not found", appID, appID + "/file/20261221/not-found.xlsx", extproto.Code__1_00_FILE_NOT_FOUND},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doDownloadUrlRequest(t, svcCtx, tc.appID, tc.path)
			if got := decodeEnvelope[any](t, rec).Code; got != int(tc.code) {
				t.Fatalf("code = %d, want %d, body=%s", got, tc.code, rec.Body.String())
			}
		})
	}
}

func TestFileDownloadUrlAllowsConfiguredSharedPrefix(t *testing.T) {
	svcCtx, root := newFileTestContext(t, 1<<20)
	sharedPath := "iecscope/tmp/exports/20261221/设备表台账.csv"
	fullPath := filepath.Join(root, filepath.FromSlash(sharedPath))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte("shared-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := doDownloadUrlRequest(t, svcCtx, "app_abc123", sharedPath)
	envelope := decodeEnvelope[types.FileDownloadUrlReply](t, rec)
	if envelope.Code != 0 || envelope.Data.Path != sharedPath || envelope.Data.Url == "" {
		t.Fatalf("shared download url = %+v", envelope)
	}
	downloadReq := httptest.NewRequest(http.MethodGet, envelope.Data.Url, nil)
	downloadRec := httptest.NewRecorder()
	FileDownloadHandler(svcCtx)(downloadRec, downloadReq)
	if downloadRec.Code != http.StatusOK || downloadRec.Body.String() != "shared-content" {
		t.Fatalf("shared download status=%d body=%q", downloadRec.Code, downloadRec.Body.String())
	}

	// 未配置的其它公共前缀仍拒绝跨应用访问。
	otherPath := "other-service/exports/a.csv"
	otherFull := filepath.Join(root, filepath.FromSlash(otherPath))
	if err := os.MkdirAll(filepath.Dir(otherFull), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherFull, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = doDownloadUrlRequest(t, svcCtx, "app_abc123", otherPath)
	if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_UNAUTHORIZED) {
		t.Fatalf("other shared prefix code = %d, body=%s", got, rec.Body.String())
	}

	// 外部导入源文件归档目录默认也允许跨应用申请下载。
	importSourcePath := "iecscope/tmp/imports/20261221/task-source.csv"
	importSourceFull := filepath.Join(root, filepath.FromSlash(importSourcePath))
	if err := os.MkdirAll(filepath.Dir(importSourceFull), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(importSourceFull, []byte("import-source"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = doDownloadUrlRequest(t, svcCtx, "app_abc123", importSourcePath)
	if got := decodeEnvelope[types.FileDownloadUrlReply](t, rec); got.Code != 0 {
		t.Fatalf("import source shared download url = %+v", got)
	}
}

func TestFileUploadSupportsCustomTicketTTL(t *testing.T) {
	svcCtx, _ := newFileTestContext(t, 1<<20)
	// 默认 TicketTTL 为 60 秒，上传显式申请 7200 秒长票据。
	body, contentType := buildMultipartUpload(t, "a.csv", "content", [2]string{"ticketTTL", "7200"})
	rec := doUploadRequest(t, svcCtx, "app_abc123", body.String(), contentType)
	envelope := decodeEnvelope[types.FileUploadReply](t, rec)
	if envelope.Code != 0 {
		t.Fatalf("upload code = %d, msg = %s", envelope.Code, envelope.Msg)
	}
	parsed, err := url.Parse(envelope.Data.Url)
	if err != nil {
		t.Fatalf("parse upload url: %v", err)
	}
	signer, err := svcCtx.FileTicketSigner()
	if err != nil {
		t.Fatal(err)
	}
	ticket := parsed.Query().Get("ticket")
	if _, err := signer.Verify(ticket, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("custom ttl ticket should still be valid after 1h: %v", err)
	}
	if _, err := signer.Verify(ticket, time.Now().Add(3*time.Hour)); !errors.Is(err, filex.ErrTicketExpired) {
		t.Fatalf("ticket verify after custom ttl err = %v, want ErrTicketExpired", err)
	}

	// 查询参数同样支持自定义有效期。
	body, contentType = buildMultipartUpload(t, "b.csv", "content")
	req := httptest.NewRequest(http.MethodPost, "/v1/file/upload?ticketTTL=3600", strings.NewReader(body.String()))
	req.Header.Set("Content-Type", contentType)
	req = req.WithContext(middleware.WithAppID(req.Context(), "app_abc123"))
	rec = httptest.NewRecorder()
	FileUploadHandler(svcCtx)(rec, req)
	envelope = decodeEnvelope[types.FileUploadReply](t, rec)
	if envelope.Code != 0 {
		t.Fatalf("upload with query ticketTTL code = %d, msg = %s", envelope.Code, envelope.Msg)
	}
	parsed, err = url.Parse(envelope.Data.Url)
	if err != nil {
		t.Fatalf("parse upload url: %v", err)
	}
	if _, err := signer.Verify(parsed.Query().Get("ticket"), time.Now().Add(30*time.Minute)); err != nil {
		t.Fatalf("query ttl ticket should still be valid after 30m: %v", err)
	}
}

func TestFileUploadDefaultsBizTypeAndSanitizesFileName(t *testing.T) {
	svcCtx, _ := newFileTestContext(t, 1<<20)
	body, contentType := buildMultipartUpload(t, `..\..\evil/台账.csv`, "a,b\n1,2\n")
	rec := doUploadRequest(t, svcCtx, "app_abc123", body.String(), contentType)
	envelope := decodeEnvelope[types.FileUploadReply](t, rec)
	if envelope.Code != 0 {
		t.Fatalf("upload code = %d, msg = %s", envelope.Code, envelope.Msg)
	}
	if envelope.Data.Name != "台账.csv" {
		t.Fatalf("name = %q", envelope.Data.Name)
	}
	if !strings.HasPrefix(envelope.Data.Path, "app_abc123/file/") {
		t.Fatalf("path = %q", envelope.Data.Path)
	}
}

func TestFileUploadErrors(t *testing.T) {
	t.Run("missing app identity", func(t *testing.T) {
		svcCtx, _ := newFileTestContext(t, 1<<20)
		body, contentType := buildMultipartUpload(t, "a.txt", "hello")
		rec := doUploadRequest(t, svcCtx, "", body.String(), contentType)
		if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_UNAUTHORIZED) {
			t.Fatalf("code = %d", got)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		svcCtx, _ := newFileTestContext(t, 1<<20)
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		_ = writer.WriteField("bizType", "ledger")
		_ = writer.Close()
		rec := doUploadRequest(t, svcCtx, "app_abc123", buf.String(), writer.FormDataContentType())
		if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_PARAM_MISSING) {
			t.Fatalf("code = %d", got)
		}
	})
	t.Run("invalid biz type", func(t *testing.T) {
		svcCtx, _ := newFileTestContext(t, 1<<20)
		body, contentType := buildMultipartUpload(t, "a.txt", "hello", [2]string{"bizType", "../escape"})
		rec := doUploadRequest(t, svcCtx, "app_abc123", body.String(), contentType)
		if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_PARAM_INVALID) {
			t.Fatalf("code = %d", got)
		}
	})
	t.Run("file too large", func(t *testing.T) {
		svcCtx, _ := newFileTestContext(t, 4)
		body, contentType := buildMultipartUpload(t, "a.txt", "12345")
		rec := doUploadRequest(t, svcCtx, "app_abc123", body.String(), contentType)
		if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_FILE_TOO_LARGE) {
			t.Fatalf("code = %d", got)
		}
	})
	t.Run("not multipart", func(t *testing.T) {
		svcCtx, _ := newFileTestContext(t, 1<<20)
		rec := doUploadRequest(t, svcCtx, "app_abc123", "hello", "text/plain")
		if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_PARAM_INVALID) {
			t.Fatalf("code = %d", got)
		}
	})
	for _, ttl := range []string{"0", "-1", "abc", "9223372036854775807"} {
		t.Run("invalid ticketTTL "+ttl, func(t *testing.T) {
			svcCtx, _ := newFileTestContext(t, 1<<20)
			body, contentType := buildMultipartUpload(t, "a.txt", "hello", [2]string{"ticketTTL", ttl})
			rec := doUploadRequest(t, svcCtx, "app_abc123", body.String(), contentType)
			if got := decodeEnvelope[any](t, rec).Code; got != int(extproto.Code__1_00_PARAM_INVALID) {
				t.Fatalf("code = %d", got)
			}
		})
	}
}

func TestFileDownloadUsesRequestedFilename(t *testing.T) {
	svcCtx, root := newFileTestContext(t, 1<<20)
	target := "app_abc123/file/20261222/stored.csv"
	fullPath := filepath.Join(root, filepath.FromSlash(target))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	signer, err := svcCtx.FileTicketSigner()
	if err != nil {
		t.Fatal(err)
	}
	ticket, err := signer.Issue(target, "app_abc123", time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		filename string
		want     string
	}{
		{"original filename", "点表台账-20261222.csv", "点表台账-20261222.csv"},
		{"sanitize traversal", "../../evil.csv", "evil.csv"},
		{"empty fallback to stored name", "", "stored.csv"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/file/download", nil)
			q := req.URL.Query()
			q.Set("path", target)
			q.Set("ticket", ticket)
			if tc.filename != "" {
				q.Set("filename", tc.filename)
			}
			req.URL.RawQuery = q.Encode()
			rec := httptest.NewRecorder()
			FileDownloadHandler(svcCtx)(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			_, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
			if err != nil {
				t.Fatalf("parse Content-Disposition %q: %v", rec.Header().Get("Content-Disposition"), err)
			}
			if params["filename"] != tc.want {
				t.Fatalf("filename = %q, want %q", params["filename"], tc.want)
			}
		})
	}
}

func TestFileDownloadRejectsInvalidTicketAndPath(t *testing.T) {
	svcCtx, root := newFileTestContext(t, 1<<20)
	target := "app_abc123/file/20261218/missing.txt"
	fullPath := filepath.Join(root, filepath.FromSlash(target))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	signer, err := svcCtx.FileTicketSigner()
	if err != nil {
		t.Fatal(err)
	}

	validTicket, err := signer.Issue(target, "app_abc123", time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	expiredTicket, err := signer.Issue(target, "app_abc123", time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	doDownload := func(path, ticket string) int {
		req := httptest.NewRequest(http.MethodGet, "/v1/file/download", nil)
		query := req.URL.Query()
		if path != "" {
			query.Set("path", path)
		}
		if ticket != "" {
			query.Set("ticket", ticket)
		}
		req.URL.RawQuery = query.Encode()
		rec := httptest.NewRecorder()
		FileDownloadHandler(svcCtx)(rec, req)
		return decodeEnvelope[any](t, rec).Code
	}

	if got := doDownload(target, "bad-ticket"); got != int(extproto.Code__1_00_PARAM_INVALID) {
		t.Fatalf("bad ticket code = %d", got)
	}
	if got := doDownload(target, expiredTicket); got != int(extproto.Code__1_00_PARAM_INVALID) {
		t.Fatalf("expired ticket code = %d", got)
	}
	if got := doDownload("app_abc123/file/20261218/other.txt", validTicket); got != int(extproto.Code__1_00_PARAM_INVALID) {
		t.Fatalf("path mismatch code = %d", got)
	}
	if got := doDownload("../../etc/passwd", validTicket); got != int(extproto.Code__1_00_PARAM_INVALID) {
		t.Fatalf("traversal code = %d", got)
	}
	if got := doDownload("", validTicket); got != int(extproto.Code__1_00_PARAM_MISSING) {
		t.Fatalf("missing path code = %d", got)
	}

	missingPath := "app_abc123/file/20261218/none.txt"
	missingTicket, err := signer.Issue(missingPath, "app_abc123", time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got := doDownload(missingPath, missingTicket); got != int(extproto.Code__1_00_FILE_NOT_FOUND) {
		t.Fatalf("missing file code = %d", got)
	}
}

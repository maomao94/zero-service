package file

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"zero-service/app/opengtw/internal/middleware"
	"zero-service/app/opengtw/internal/svc"
	"zero-service/app/opengtw/internal/types"
	"zero-service/common/carbonx"
	"zero-service/common/tool"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	xerrors "github.com/zeromicro/x/errors"
)

type FileUploadLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	r      *http.Request
}

// 上传文件（multipart/form-data，字段 file）
func NewFileUploadLogic(ctx context.Context, svcCtx *svc.ServiceContext, r *http.Request) *FileUploadLogic {
	return &FileUploadLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
		r:      r,
	}
}

func (l *FileUploadLogic) FileUpload(req *types.FileUploadRequest) (resp *types.FileUploadReply, err error) {
	if l.r == nil {
		return nil, xerrors.New(int(extproto.Code__1_00_INTERNAL), "上传请求无效")
	}
	appID := strings.TrimSpace(middleware.AppIDFromContext(l.ctx))
	if !validSegment(appID) {
		return nil, xerrors.New(int(extproto.Code__1_00_UNAUTHORIZED), "缺少应用身份")
	}

	bizTypeRaw := ""
	if req != nil {
		bizTypeRaw = req.BizType
	}
	if strings.TrimSpace(bizTypeRaw) == "" {
		bizTypeRaw = l.r.URL.Query().Get("bizType")
	}
	bizType, err := normalizeBizType(bizTypeRaw)
	if err != nil {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), err.Error())
	}
	ticketTTLRaw := l.r.URL.Query().Get("ticketTTL")
	if req != nil && req.TicketTTL != 0 {
		ticketTTLRaw = strconv.FormatInt(req.TicketTTL, 10)
	}

	fileCfg := l.svcCtx.Config.File
	rootPath := fileCfg.EffectiveRootPath()
	maxSize := fileCfg.EffectiveMaxSize()
	if maxSize <= 0 {
		return nil, xerrors.New(int(extproto.Code__1_00_INTERNAL), "文件大小限制配置不正确")
	}
	rootAbs, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, xerrors.New(int(extproto.Code__1_00_INTERNAL), "文件存储目录配置不正确")
	}

	reader, err := l.r.MultipartReader()
	if err != nil {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "请使用 multipart/form-data 上传文件")
	}

	if err := os.MkdirAll(filepath.Join(rootPath, appID), 0o755); err != nil {
		l.Errorf("create file upload directory failed app_id=%s: %v", appID, err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "创建上传目录失败")
	}
	tmpFile, err := os.CreateTemp(filepath.Join(rootPath, appID), ".upload-*")
	if err != nil {
		l.Errorf("create upload temp file failed app_id=%s: %v", appID, err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "创建临时文件失败")
	}
	tmpPath := tmpFile.Name()
	renamed := false
	success := false
	finalPath := ""
	defer func() {
		_ = tmpFile.Close()
		if !renamed {
			_ = os.Remove(tmpPath)
		}
		if !success && finalPath != "" && strings.HasPrefix(finalPath, rootAbs+string(filepath.Separator)) {
			_ = os.Remove(finalPath)
		}
	}()

	var (
		originalName string
		contentType  string
		written      int64
		foundFile    bool
	)
	for {
		part, partErr := reader.NextPart()
		if errors.Is(partErr, io.EOF) {
			break
		}
		if partErr != nil {
			if isMaxBytesError(partErr) {
				return nil, xerrors.New(int(extproto.Code__1_00_FILE_TOO_LARGE), "文件过大")
			}
			if errors.Is(partErr, errFileTooLarge) {
				return nil, xerrors.New(int(extproto.Code__1_00_FILE_TOO_LARGE), "文件过大")
			}
			return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "解析上传表单失败")
		}

		switch part.FormName() {
		case "bizType":
			value, readErr := io.ReadAll(io.LimitReader(part, 256))
			_ = part.Close()
			if readErr != nil {
				if isMaxBytesError(readErr) {
					return nil, xerrors.New(int(extproto.Code__1_00_FILE_TOO_LARGE), "文件过大")
				}
				return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "解析上传表单失败")
			}
			parsed, parseErr := normalizeBizType(string(value))
			if parseErr != nil {
				return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), parseErr.Error())
			}
			bizType = parsed
		case "ticketTTL":
			value, readErr := io.ReadAll(io.LimitReader(part, 32))
			_ = part.Close()
			if readErr != nil {
				if isMaxBytesError(readErr) {
					return nil, xerrors.New(int(extproto.Code__1_00_FILE_TOO_LARGE), "文件过大")
				}
				return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "解析上传表单失败")
			}
			ticketTTLRaw = strings.TrimSpace(string(value))
		case "file":
			if foundFile {
				_ = part.Close()
				continue
			}
			originalName = sanitizeOriginalFileName(part.FileName())
			if originalName == "" {
				_ = part.Close()
				return nil, xerrors.New(int(extproto.Code__1_00_PARAM_MISSING), "缺少上传文件 file")
			}
			contentType = strings.TrimSpace(part.Header.Get("Content-Type"))
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			written, err = copyWithLimit(tmpFile, part, maxSize)
			_ = part.Close()
			if err != nil {
				if errors.Is(err, errFileTooLarge) || isMaxBytesError(err) {
					return nil, xerrors.New(int(extproto.Code__1_00_FILE_TOO_LARGE), "文件过大")
				}
				l.Errorf("upload file copy failed app_id=%s: %v", appID, err)
				return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "文件上传失败")
			}
			foundFile = true
		default:
			_ = part.Close()
		}
	}
	if !foundFile {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_MISSING), "缺少上传文件 file")
	}
	ttlSeconds, err := resolveUploadTicketTTL(ticketTTLRaw, fileCfg.EffectiveTicketTTL())
	if err != nil {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), err.Error())
	}

	if err := tmpFile.Close(); err != nil {
		l.Errorf("close upload temp file failed app_id=%s: %v", appID, err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "文件上传失败")
	}

	id, err := tool.SimpleUUID()
	if err != nil {
		l.Errorf("generate file id failed: %v", err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "生成文件名失败")
	}
	relPath := path.Join(appID, bizType, carbonx.NowDateCompact(), id+safeExtension(originalName))
	relPath, fullPath, err := resolveStoredPath(rootPath, relPath)
	if err != nil {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), err.Error())
	}
	if !strings.HasPrefix(fullPath, rootAbs+string(filepath.Separator)) {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "文件路径不合法")
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		l.Errorf("create upload target directory failed path=%s: %v", relPath, err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "创建上传目录失败")
	}
	if err := os.Rename(tmpPath, fullPath); err != nil {
		l.Errorf("move uploaded file failed path=%s: %v", relPath, err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "保存文件失败")
	}
	renamed = true
	finalPath = fullPath
	_ = os.Chmod(fullPath, 0o644)

	signer, err := l.svcCtx.FileTicketSigner()
	if err != nil {
		l.Errorf("init file ticket signer failed: %v", err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "生成下载票据失败")
	}
	ttl := time.Duration(ttlSeconds) * time.Second
	expiresAt := time.Now().Add(ttl)
	ticket, err := signer.Issue(relPath, appID, expiresAt)
	if err != nil {
		l.Errorf("issue file ticket failed path=%s: %v", relPath, err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "生成下载票据失败")
	}
	downloadUrl, err := buildDownloadUrl(fileCfg.EffectiveDownloadUrl(), relPath, ticket)
	if err != nil {
		l.Errorf("build file download url failed: %v", err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_UPLOAD_FAILED), "生成下载地址失败")
	}

	l.Infof("file uploaded app_id=%s path=%s size=%d", appID, relPath, written)
	success = true
	return &types.FileUploadReply{
		Name:        originalName,
		Path:        relPath,
		BizType:     bizType,
		Size:        written,
		ContentType: contentType,
		Url:         downloadUrl,
		ExpiresAt:   carbonx.FormatDateTime(expiresAt),
	}, nil
}

package file

import (
	"context"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zero-service/app/opengtw/internal/svc"
	"zero-service/app/opengtw/internal/types"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	xerrors "github.com/zeromicro/x/errors"
)

type FileDownloadLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 下载文件（临时票据访问，不校验 Basic）
func NewFileDownloadLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FileDownloadLogic {
	return &FileDownloadLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FileDownloadLogic) FileDownload(req *types.FileDownloadRequest, w http.ResponseWriter, r *http.Request) error {
	if req == nil {
		return xerrors.New(int(extproto.Code__1_00_PARAM_MISSING), "缺少下载参数")
	}
	reqPath := strings.TrimSpace(req.Path)
	ticket := strings.TrimSpace(req.Ticket)
	if reqPath == "" || ticket == "" {
		return xerrors.New(int(extproto.Code__1_00_PARAM_MISSING), "path 和 ticket 不能为空")
	}

	signer, err := l.svcCtx.FileTicketSigner()
	if err != nil {
		l.Errorf("init file ticket signer failed: %v", err)
		return xerrors.New(int(extproto.Code__1_00_FILE_DOWNLOAD_FAILED), "文件下载失败")
	}
	payload, err := signer.Verify(ticket, time.Now())
	if err != nil {
		return xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "下载票据无效或已过期")
	}
	if payload.Path != reqPath {
		return xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "下载票据与文件不匹配")
	}

	_, fullPath, err := resolveStoredPath(l.svcCtx.Config.File.EffectiveRootPath(), payload.Path)
	if err != nil {
		return xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), err.Error())
	}
	f, err := os.Open(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return xerrors.New(int(extproto.Code__1_00_FILE_NOT_FOUND), "文件不存在")
		}
		l.Errorf("open file failed path=%s: %v", payload.Path, err)
		return xerrors.New(int(extproto.Code__1_00_FILE_DOWNLOAD_FAILED), "文件下载失败")
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		l.Errorf("stat file failed path=%s: %v", payload.Path, err)
		return xerrors.New(int(extproto.Code__1_00_FILE_DOWNLOAD_FAILED), "文件下载失败")
	}
	if stat.IsDir() {
		return xerrors.New(int(extproto.Code__1_00_FILE_NOT_FOUND), "文件不存在")
	}

	if contentType := mime.TypeByExtension(filepath.Ext(stat.Name())); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	downloadName := resolveDownloadFileName(req.Filename, stat.Name())
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": downloadName})
	if disposition != "" {
		w.Header().Set("Content-Disposition", disposition)
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, stat.Name(), stat.ModTime(), f)
	return nil
}

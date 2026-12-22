// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package file

import (
	"context"
	"os"
	"strings"
	"time"

	"zero-service/app/opengtw/internal/config"
	"zero-service/app/opengtw/internal/middleware"
	"zero-service/app/opengtw/internal/svc"
	"zero-service/app/opengtw/internal/types"
	"zero-service/common/carbonx"
	"zero-service/common/filex"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	xerrors "github.com/zeromicro/x/errors"
)

type FileDownloadUrlLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 申请文件临时下载地址（Basic 鉴权，仅允许申请当前应用目录内文件）
func NewFileDownloadUrlLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FileDownloadUrlLogic {
	return &FileDownloadUrlLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FileDownloadUrlLogic) FileDownloadUrl(req *types.FileDownloadUrlRequest) (*types.FileDownloadUrlReply, error) {
	if req == nil || strings.TrimSpace(req.Path) == "" {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_MISSING), "path 不能为空")
	}
	appID := strings.TrimSpace(middleware.AppIDFromContext(l.ctx))
	if !validSegment(appID) {
		return nil, xerrors.New(int(extproto.Code__1_00_UNAUTHORIZED), "缺少应用身份")
	}
	fileCfg := l.svcCtx.Config.File
	signer, err := l.svcCtx.FileTicketSigner()
	if err != nil {
		l.Errorf("init file ticket signer failed: %v", err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_DOWNLOAD_FAILED), "生成下载票据失败")
	}
	issuer := &downloadUrlIssuer{
		Logger:    l.Logger,
		fileCfg:   fileCfg,
		appID:     appID,
		signer:    signer,
		expiresAt: time.Now().Add(time.Duration(fileCfg.EffectiveTicketTTL()) * time.Second),
	}
	return issuer.issue(req.Path)
}

// downloadUrlIssuer 复用已初始化的票据签名器与统一过期时间，批量签发时只初始化一次。
type downloadUrlIssuer struct {
	logx.Logger
	fileCfg   config.FileConfig
	appID     string
	signer    *filex.TicketSigner
	expiresAt time.Time
}

// issue 校验路径权限和文件存在性，并签发单条带票据下载地址。
func (i *downloadUrlIssuer) issue(rawPath string) (*types.FileDownloadUrlReply, error) {
	if strings.TrimSpace(rawPath) == "" {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_MISSING), "path 不能为空")
	}
	relPath, err := filex.CleanStoredPath(rawPath)
	if err != nil {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), err.Error())
	}
	if !fileDownloadPathAllowed(relPath, i.appID, i.fileCfg.EffectiveSharedDownloadPrefixes()) {
		return nil, xerrors.New(int(extproto.Code__1_00_UNAUTHORIZED), "无权申请该文件下载地址")
	}
	_, fullPath, err := resolveStoredPath(i.fileCfg.EffectiveRootPath(), relPath)
	if err != nil {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), err.Error())
	}
	stat, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, xerrors.New(int(extproto.Code__1_00_FILE_NOT_FOUND), "文件不存在")
		}
		i.Errorf("stat file failed path=%s: %v", relPath, err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_DOWNLOAD_FAILED), "文件下载失败")
	}
	if stat.IsDir() {
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_NOT_FOUND), "文件不存在")
	}
	ticket, err := i.signer.Issue(relPath, i.appID, i.expiresAt)
	if err != nil {
		i.Errorf("issue file ticket failed path=%s: %v", relPath, err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_DOWNLOAD_FAILED), "生成下载票据失败")
	}
	downloadUrl, err := buildDownloadUrl(i.fileCfg.EffectiveDownloadUrl(), relPath, ticket)
	if err != nil {
		i.Errorf("build file download url failed: %v", err)
		return nil, xerrors.New(int(extproto.Code__1_00_FILE_DOWNLOAD_FAILED), "生成下载地址失败")
	}
	return &types.FileDownloadUrlReply{
		Path:      relPath,
		Url:       downloadUrl,
		ExpiresAt: carbonx.FormatDateTime(i.expiresAt),
	}, nil
}

// fileDownloadPathAllowed 判断应用是否有权申请该文件的临时下载地址：
// 默认仅允许本应用目录，另允许配置的公共共享目录前缀（如 iecscope/tmp/exports、iecscope/import-sources）。
func fileDownloadPathAllowed(relPath, appID string, sharedPrefixes []string) bool {
	if strings.HasPrefix(relPath, appID+"/") {
		return true
	}
	for _, raw := range sharedPrefixes {
		prefix, err := filex.CleanStoredPath(raw)
		if err != nil || prefix == "" {
			continue
		}
		if strings.HasPrefix(relPath, prefix+"/") {
			return true
		}
	}
	return false
}

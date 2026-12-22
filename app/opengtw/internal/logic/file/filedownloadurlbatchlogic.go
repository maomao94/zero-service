// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package file

import (
	"context"
	"strings"
	"time"

	"zero-service/app/opengtw/internal/middleware"
	"zero-service/app/opengtw/internal/svc"
	"zero-service/app/opengtw/internal/types"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	xerrors "github.com/zeromicro/x/errors"
)

// maxFileDownloadUrlBatchSize 是单次批量申请下载地址的路径数量上限，避免一次请求签发过多票据。
const maxFileDownloadUrlBatchSize = 100

type FileDownloadUrlBatchLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// 批量申请文件临时下载地址（Basic 鉴权，单项失败不影响整批，单次最多 100 条）
func NewFileDownloadUrlBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FileDownloadUrlBatchLogic {
	return &FileDownloadUrlBatchLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FileDownloadUrlBatchLogic) FileDownloadUrlBatch(req *types.FileDownloadUrlBatchRequest) (*types.FileDownloadUrlBatchReply, error) {
	if req == nil || len(req.Paths) == 0 {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_MISSING), "paths 不能为空")
	}
	if len(req.Paths) > maxFileDownloadUrlBatchSize {
		return nil, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "paths 数量不能超过 100")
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
	items := make([]types.FileDownloadUrlBatchItem, 0, len(req.Paths))
	for _, rawPath := range req.Paths {
		item := types.FileDownloadUrlBatchItem{Path: rawPath}
		reply, issueErr := issuer.issue(rawPath)
		if issueErr != nil {
			item.Code, item.Msg = errx.NormalizeError(issueErr)
			items = append(items, item)
			continue
		}
		item.Url = reply.Url
		item.ExpiresAt = reply.ExpiresAt
		items = append(items, item)
	}
	return &types.FileDownloadUrlBatchReply{Items: items}, nil
}

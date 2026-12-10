package logic

import (
	"context"
	"errors"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type DeleteDeviceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeleteDeviceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteDeviceLogic {
	return &DeleteDeviceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 设备维护：删除（存在关联点位时拒绝）
func (l *DeleteDeviceLogic) DeleteDevice(in *ieccaller.DeleteDeviceReq) (*ieccaller.DeleteDeviceRes, error) {
	store := l.svcCtx.IecDeviceStore
	if store == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "device store is not initialized")
	}
	id := strings.TrimSpace(in.GetId())
	if id == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "id 不能为空")
	}

	device, err := store.Delete(l.ctx, id, currentOperator(l.ctx))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "设备不存在")
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_BIZ, err, "删除设备失败，请先解绑设备下的点位")
	}
	clearDeviceMappingCache(l.ctx, l.svcCtx, device)
	return &ieccaller.DeleteDeviceRes{Deleted: true}, nil
}

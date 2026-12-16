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

type DeletePointMappingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeletePointMappingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePointMappingLogic {
	return &DeletePointMappingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 点位映射维护：删除（关系库真删除，保留时序库子表结构与历史数据）
func (l *DeletePointMappingLogic) DeletePointMapping(in *ieccaller.DeletePointMappingReq) (*ieccaller.DeletePointMappingRes, error) {
	id := strings.TrimSpace(in.GetId())
	if id == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "id 不能为空")
	}

	store := l.svcCtx.DevicePointMappingStore
	mapping, err := store.Delete(l.ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "点位映射不存在")
		}
		l.Errorf("删除点位映射失败 | Delete point mapping failed, id: %s, error: %v", id, err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_BIZ, err, "删除点位映射失败")
	}

	// 清除该点位的缓存（本地）
	if mapping.PointId.Valid && mapping.PointId.String != "" {
		_ = store.RemoveCache(l.ctx, mapping.PointId.String)
	}

	// 广播清除缓存（通知其他实例），确保点位重新上报时按首次上报初始化映射
	if mapping.PointId.Valid && mapping.PointId.String != "" {
		if err := l.svcCtx.PushPbBroadcast(l.ctx, ieccaller.IecCaller_ClearPointMappingCache_FullMethodName, &ieccaller.ClearPointMappingCacheReq{
			Keys: []string{mapping.PointId.String},
		}); err != nil {
			l.Errorf("broadcast clear point mapping cache failed | 广播清除点位映射缓存失败, pointId: %s, error: %v", mapping.PointId.String, err)
		}
	}

	return &ieccaller.DeletePointMappingRes{}, nil
}

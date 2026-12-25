package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

const syncPointMappingTagsMaxPoints = 200

// SyncPointMappingTagsLogic 点位映射 TDengine 子表标签同步。
type SyncPointMappingTagsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSyncPointMappingTagsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SyncPointMappingTagsLogic {
	return &SyncPointMappingTagsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SyncPointMappingTags 按关系库当前映射刷新已落库子表的设备/业务类型标签；
// 单次最多 200 个点位，未落库或映射不存在的点位按跳过处理。
func (l *SyncPointMappingTagsLogic) SyncPointMappingTags(in *iecscope.SyncPointMappingTagsReq) (*iecscope.SyncPointMappingTagsRes, error) {
	if len(in.GetPointIds()) == 0 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "pointIds 不能为空")
	}
	if len(in.GetPointIds()) > syncPointMappingTagsMaxPoints {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
			"pointIds 单次最多 %d 个", syncPointMappingTagsMaxPoints)
	}
	for _, pointID := range in.GetPointIds() {
		if strings.TrimSpace(pointID) == "" {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "pointIds 不能包含空值")
		}
	}
	if l.svcCtx.PointTagSyncer == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "标签同步器未初始化")
	}
	pointIDs := in.GetPointIds()
	result, syncErr := l.svcCtx.PointTagSyncer.Sync(l.ctx, pointIDs)
	if l.svcCtx.IecCallerClient == nil {
		l.Errorf("clear point mapping cache skipped after tag sync | 未配置 IecCallerConf，无法清除点位映射缓存, point_count=%d", len(pointIDs))
	} else if _, err := l.svcCtx.IecCallerClient.ClearPointMappingCache(l.ctx, &ieccaller.ClearPointMappingCacheReq{
		Keys: pointIDs,
	}); err != nil {
		l.Errorf("clear point mapping cache after tag sync failed | 标签同步后清除点位映射缓存失败, point_count=%d, error=%v", len(pointIDs), err)
	}
	if syncErr != nil {
		l.Errorf("sync point mapping tags failed | 同步点位映射标签失败, point_count=%d, synced=%d, skipped=%d, error=%v",
			len(pointIDs), result.Synced, result.Skipped, syncErr)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, syncErr, "同步点位映射标签失败")
	}
	l.Infof("sync point mapping tags | 点位映射标签同步完成, point_count=%d, synced=%d, skipped=%d",
		len(pointIDs), result.Synced, result.Skipped)
	return &iecscope.SyncPointMappingTagsRes{
		Synced:  result.Synced,
		Skipped: result.Skipped,
	}, nil
}

package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// requireIecCallerClient 返回下游 ieccaller 客户端；未配置 IecCallerConf 时返回内部错误。
func requireIecCallerClient(svcCtx *svc.ServiceContext) (ieccaller.IecCallerClient, error) {
	if svcCtx == nil || svcCtx.IecCallerClient == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "iecscope 未配置 IecCallerConf，无法处理点位映射变更")
	}
	return svcCtx.IecCallerClient, nil
}

// syncPointTagsAfterMutation 在关系库绑定变更成功后同步已落库子表标签。
// 标签同步失败只记录错误日志，不回滚已提交的关系库映射变更。
func syncPointTagsAfterMutation(ctx context.Context, svcCtx *svc.ServiceContext, pointIDs []string) (synced, skipped int32) {
	if len(pointIDs) == 0 || svcCtx == nil || svcCtx.PointTagSyncer == nil {
		return 0, 0
	}
	result, err := svcCtx.PointTagSyncer.Sync(ctx, pointIDs)
	if err != nil {
		logx.WithContext(ctx).Errorf("sync point mapping tags after mutation failed | 点位映射标签同步失败, point_count=%d, synced=%d, skipped=%d, error=%v",
			len(pointIDs), result.Synced, result.Skipped, err)
	}
	return result.Synced, result.Skipped
}

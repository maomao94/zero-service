package logic

import (
	"context"
	"errors"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/third_party/extproto"

	"github.com/duke-git/lancet/v2/slice"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type UnbindBusinessTypePointsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUnbindBusinessTypePointsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnbindBusinessTypePointsLogic {
	return &UnbindBusinessTypePointsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UnbindBusinessTypePoints 批量解绑业务类型下的点位：同场站、单次最多 200 个，点位需全部当前绑定到该业务类型。
func (l *UnbindBusinessTypePointsLogic) UnbindBusinessTypePoints(in *ieccaller.UnbindBusinessTypePointsReq) (*ieccaller.UnbindBusinessTypePointsRes, error) {
	station := strings.TrimSpace(in.GetStation())
	if station == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "station 不能为空")
	}
	if err := util.ValidateTopicSegment("station", station, util.StationMaxBytes); err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}
	businessType := strings.TrimSpace(in.GetBusinessType())
	if businessType == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "businessType 不能为空")
	}
	if businessType == util.Unassigned {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "businessType 不能使用保留值 %s", util.Unassigned)
	}
	if err := util.ValidateTopicSegment("businessType", businessType, util.BusinessTypeMaxBytes); err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}
	rawPointIDs := in.GetPointIds()
	if len(rawPointIDs) == 0 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "pointIds 不能为空")
	}
	if len(rawPointIDs) > 200 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "pointIds 单次最多 200 个")
	}
	if slice.Some(rawPointIDs, func(_ int, id string) bool { return id == "" }) {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "pointIds 不能包含空值")
	}
	pointIDs := slice.Unique(rawPointIDs)

	// 解绑不要求业务类型处于启用状态，确保停用前遗留数据也能完成解绑。
	if _, err := l.svcCtx.BusinessTypeStore.GetByCode(l.ctx, businessType); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "业务类型 %s 不存在", businessType)
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询业务类型失败")
	}

	rows, err := l.svcCtx.DevicePointMappingStore.FindByPointIDs(l.ctx, pointIDs)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询点位映射失败")
	}
	if len(rows) != len(pointIDs) {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
			"有 %d 个点位不存在或已删除，请刷新后重试", len(pointIDs)-len(rows))
	}
	conflictCount := 0
	for i := range rows {
		if rows[i].Station != station {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
				"点位 %s 属于场站 %s，与当前场站 %s 不一致，禁止跨场站操作",
				rows[i].PointId, rows[i].Station, station)
		}
		if rows[i].BusinessType != businessType {
			conflictCount++
		}
	}
	if conflictCount > 0 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
			"有 %d 个点位当前未绑定业务类型 %s，无法解绑", conflictCount, businessType)
	}

	updates := map[string]any{"business_type": util.Unassigned}
	if operator := currentOperator(l.ctx); operator != "" {
		updates["update_user"] = operator
	}
	updated, err := l.svcCtx.DevicePointMappingStore.BatchUpdateByPointIDs(l.ctx, station, pointIDs, updates)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "批量解绑业务类型点位失败")
	}
	if updated != int64(len(pointIDs)) {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "点位绑定状态已变化，请刷新后重试")
	}
	if err := l.svcCtx.DevicePointMappingStore.RemoveCache(l.ctx, pointIDs...); err != nil {
		l.Errorf("clear point mapping cache failed | 清除点位映射缓存失败, count: %d, error: %v", len(pointIDs), err)
	}
	if err := l.svcCtx.PushPbBroadcast(l.ctx, ieccaller.IecCaller_ClearPointMappingCache_FullMethodName, &ieccaller.ClearPointMappingCacheReq{
		Keys: pointIDs,
	}); err != nil {
		l.Errorf("broadcast clear point mapping cache failed | 广播清除点位映射缓存失败, count: %d, error: %v", len(pointIDs), err)
	}
	return &ieccaller.UnbindBusinessTypePointsRes{}, nil
}

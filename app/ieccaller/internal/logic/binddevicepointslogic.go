package logic

import (
	"context"
	"strings"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/third_party/extproto"

	"github.com/duke-git/lancet/v2/slice"
	"github.com/zeromicro/go-zero/core/logx"
)

type BindDevicePointsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewBindDevicePointsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BindDevicePointsLogic {
	return &BindDevicePointsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// BindDevicePoints 批量绑定点位到设备：同场站、单次最多 200 个，仅未绑定设备的点位可绑定。
func (l *BindDevicePointsLogic) BindDevicePoints(in *ieccaller.BindDevicePointsReq) (*ieccaller.BindDevicePointsRes, error) {
	station := strings.TrimSpace(in.GetStation())
	if station == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "station 不能为空")
	}
	if err := util.ValidateTopicSegment("station", station, util.StationMaxBytes); err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}
	deviceID := strings.TrimSpace(in.GetDeviceId())
	if deviceID == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "deviceId 不能为空")
	}
	if deviceID == util.Unassigned {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "deviceId 不能使用保留值 %s", util.Unassigned)
	}
	if err := util.ValidateTopicSegment("deviceId", deviceID, util.DeviceIDMaxBytes); err != nil {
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

	devices, err := l.svcCtx.IecDeviceStore.FindByStationDeviceIDs(l.ctx, station, []string{deviceID})
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询设备失败")
	}
	if _, exists := devices[deviceID]; !exists {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
			"设备 %s 在场站 %s 中不存在，禁止跨场站操作", deviceID, station)
	}

	rows, err := l.svcCtx.DevicePointMappingStore.FindByPointIDs(l.ctx, pointIDs)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询点位映射失败")
	}
	if len(rows) != len(pointIDs) {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
			"有 %d 个点位不存在或已删除，请刷新后重试", len(pointIDs)-len(rows))
	}
	boundCount := 0
	for i := range rows {
		if rows[i].Station != station {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
				"点位 %s 属于场站 %s，与当前场站 %s 不一致，禁止跨场站操作",
				rows[i].PointId, rows[i].Station, station)
		}
		if strings.TrimSpace(rows[i].DeviceId) != util.Unassigned {
			boundCount++
		}
	}
	if boundCount > 0 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID,
			"有 %d 个点位已绑定设备，请先解绑或刷新后重试", boundCount)
	}

	updates := map[string]any{"device_id": deviceID}
	if operator := currentOperator(l.ctx); operator != "" {
		updates["update_user"] = operator
	}
	updated, err := l.svcCtx.DevicePointMappingStore.BatchUpdateByPointIDs(l.ctx, station, pointIDs, updates)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "批量绑定点位到设备失败")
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
	return &ieccaller.BindDevicePointsRes{}, nil
}

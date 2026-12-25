package logic

import (
	"context"
	"fmt"

	"github.com/doug-martin/goqu/v9"
	"zero-service/app/iecscope/iecscope"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/model"
	"zero-service/third_party/extproto"
)

// listPointPage 按 point_id 游标从关系库点位映射表查询一页点位。
//
// 旧实现直接对 TDengine 超表做 GROUP BY TBNAME + ORDER BY tag_point_id LIMIT，
// 在万级子表超表上会先遍历全部子表 tag 再截断，单页耗时可达数秒。
// 现在先由关系库完成范围过滤与游标分页，QueryLatest 再用当页 point_id
// 批量回查时序库 LAST_ROW；关系库有映射但时序库尚无数据的点位仍按原语义跳过。
func listPointPage(
	ctx context.Context,
	store *model.DevicePointMappingStore,
	filter scopeFilter,
	info pointTypeInfo,
	pageSize int,
	cursor string,
) ([]*iecscope.PointItem, string, error) {
	if cursor != "" {
		// 游标内容必须是合法 pointId，杜绝"格式正确的 base64 解出垃圾串"静默变成错误条件。
		if !util.ValidPointID(cursor) {
			return nil, "", errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
		}
	}

	rows, err := store.FindPointPageByCursor(ctx, model.DevicePointMappingFilter{
		Station:       filter.stationID,
		LinkIds:       filter.linkIDs,
		PointIds:      filter.pointIDs,
		DeviceIds:     filter.deviceIDs,
		BusinessTypes: filter.businessTypes,
		PointTypes:    []int{int(info.pointType)},
	}, cursor, pageSize+1)
	if err != nil {
		return nil, "", err
	}

	hasMore := len(rows) > pageSize
	if hasMore {
		rows = rows[:pageSize]
	}
	points := make([]*iecscope.PointItem, 0, len(rows))
	for i := range rows {
		points = append(points, pointItemFromMapping(&rows[i], info))
	}
	nextPageToken := ""
	if hasMore && len(points) > 0 {
		nextPageToken = encodeToken(points[len(points)-1].GetPointId())
	}
	return points, nextPageToken, nil
}

// pointItemFromMapping 把关系库点位映射转换为点位元数据。
func pointItemFromMapping(mapping *model.IecDevicePointMapping, info pointTypeInfo) *iecscope.PointItem {
	deviceID := mapping.DeviceId
	if deviceID == "" {
		deviceID = util.Unassigned
	}
	businessType := mapping.BusinessType
	if businessType == "" {
		businessType = util.Unassigned
	}
	return &iecscope.PointItem{
		PointId:      mapping.PointId,
		StationId:    mapping.Station,
		LinkId:       mapping.LinkId,
		PointType:    info.pointType,
		ValueType:    info.valueType,
		Coa:          uint32(mapping.Coa),
		Ioa:          uint32(mapping.Ioa),
		DeviceId:     deviceID,
		BusinessType: businessType,
	}
}

// resolvePointInfo 根据 point_id 反查所属点位类型。
//
// 点位元数据存在于落库标签中，通过 information_schema 定位一次，
// 避免对 13 张稳定表逐个探测。未落库过的点位返回 ok=false。
func resolvePointInfo(ctx context.Context, db *tsdbx.DB, pointID string) (pointTypeInfo, bool, error) {
	query := db.SelectFrom("information_schema.ins_tags").
		Select(goqu.C("stable_name")).
		Where(
			goqu.C("db_name").Eq(db.DBName()),
			goqu.C("tag_name").Eq("tag_point_id"),
			goqu.C("tag_value").Eq(pointID),
		).
		Limit(2)
	var rows []stableRow
	if err := db.ScanStructs(ctx, query, &rows); err != nil {
		return pointTypeInfo{}, false, err
	}
	if len(rows) == 0 {
		return pointTypeInfo{}, false, nil
	}
	if len(rows) > 1 {
		// point_id 不含类型信息，同一 (linkId, coa, ioa) 变更业务类型会在多张超表出现同一
		// tag_point_id；静默取首行会导致曲线在两张表间翻转，显式报错优于静默错数据。
		return pointTypeInfo{}, false, fmt.Errorf("pointId %s 命中多张超表，点位类型存在歧义，请检查点位配置", pointID)
	}
	info, ok := pointTypeInfoByStable[rows[0].StableName]
	return info, ok, nil
}

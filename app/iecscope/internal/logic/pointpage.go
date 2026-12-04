package logic

import (
	"context"
	"fmt"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/dbx"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"

	"github.com/doug-martin/goqu/v9"
)

// listPointPage 按 point_id 游标在单张稳定表中查询一页点位。
func listPointPage(ctx context.Context, db *tsdbx.DB, filter scopeFilter, info pointTypeInfo, pageSize int, cursor string) ([]*iecscope.PointItem, string, error) {
	query := db.From(info.stable).
		Select(append(pointTags(), goqu.L("MAX(device_name)").As("device_name"))...).
		GroupBy(tsdbx.TBName()).
		Order(goqu.C("tag_point_id").Asc()).
		Limit(uint(pageSize + 1))
	query = filter.apply(query)
	if cursor != "" {
		// 游标内容必须是合法 pointId，杜绝"格式正确的 base64 解出垃圾串"静默变成错误条件。
		if !util.ValidPointID(cursor) {
			return nil, "", errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
		}
		query = query.Where(goqu.C("tag_point_id").Gt(cursor))
	}
	var rows []pointRow
	if err := db.ScanStructs(ctx, query, &rows); err != nil {
		return nil, "", err
	}

	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	points := make([]*iecscope.PointItem, 0, len(rows))
	for _, row := range rows {
		points = append(points, row.toPointItem(info))
	}
	nextPageToken := ""
	if hasMore && len(points) > 0 {
		nextPageToken = encodeToken(points[len(points)-1].GetPointId())
	}
	return points, nextPageToken, nil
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

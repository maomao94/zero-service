package logic

import (
	"context"
	"math"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/iec104/util"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// defaultPointSubtablePageSize / maxPointSubtablePageSize 历史指纹子表分页默认值与上限。
	defaultPointSubtablePageSize = 20
	maxPointSubtablePageSize     = 200
)

type pointSubtableCountRow struct {
	Cnt int64 `db:"cnt"`
}

type pointSubtableTableRow struct {
	TableName  string `db:"table_name"`
	StableName string `db:"stable_name"`
}

type pointSubtableTagRow struct {
	TableName string `db:"table_name"`
	TagName   string `db:"tag_name"`
	TagValue  string `db:"tag_value"`
}

// ListPointSubtablesLogic 点位历史指纹子表查询。
type ListPointSubtablesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListPointSubtablesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPointSubtablesLogic {
	return &ListPointSubtablesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListPointSubtables 按时序库 metadata 查询指定 point_id 存在的全部绑定指纹子表。
// 不扫描业务数据；stable 为空时在内置超表范围内查询，返回结果按超表名、子表名升序分页。
func (l *ListPointSubtablesLogic) ListPointSubtables(in *iecscope.ListPointSubtablesReq) (*iecscope.ListPointSubtablesRes, error) {
	pointID := strings.TrimSpace(in.GetPointId())
	if pointID == "" {
		return nil, paramMissing("point_id 不能为空")
	}
	if !util.ValidPointID(pointID) {
		return nil, paramInvalid("point_id 不合法: %s", pointID)
	}
	pageNum, pageSize, err := normalizePage(in.GetPageNum(), in.GetPageSize(), defaultPointSubtablePageSize, maxPointSubtablePageSize)
	if err != nil {
		return nil, err
	}
	if pageNum-1 > math.MaxInt/int64(pageSize) {
		return nil, paramRange("pageNum 超出范围")
	}
	offset := int((pageNum - 1) * int64(pageSize))

	stables, err := resolvePointSubtableStables(strings.TrimSpace(in.GetStable()))
	if err != nil {
		return nil, err
	}
	dbName := l.svcCtx.DB.DBName()

	totalQuery := l.svcCtx.DB.SelectFrom("information_schema.ins_tags").
		Select(goqu.L("COUNT(*)").As("cnt")).
		Where(
			goqu.C("db_name").Eq(dbName),
			goqu.C("stable_name").In(stables),
			goqu.C("tag_name").Eq("tag_point_id"),
			goqu.C("tag_value").Eq(pointID),
		)
	var countRows []pointSubtableCountRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, totalQuery, &countRows); err != nil {
		return nil, dbError(err)
	}
	var total int64
	if len(countRows) > 0 {
		total = countRows[0].Cnt
	}
	res := &iecscope.ListPointSubtablesRes{
		Items: []*iecscope.PointSubtableInfo{},
		Total: total,
	}
	if total == 0 || int64(offset) >= total {
		return res, nil
	}

	pageQuery := l.svcCtx.DB.SelectFrom("information_schema.ins_tags").
		Select(goqu.C("table_name"), goqu.C("stable_name")).
		Where(
			goqu.C("db_name").Eq(dbName),
			goqu.C("stable_name").In(stables),
			goqu.C("tag_name").Eq("tag_point_id"),
			goqu.C("tag_value").Eq(pointID),
		).
		Order(goqu.C("stable_name").Asc(), goqu.C("table_name").Asc()).
		Limit(uint(pageSize)).
		Offset(uint(offset))
	var tables []pointSubtableTableRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, pageQuery, &tables); err != nil {
		return nil, dbError(err)
	}
	if len(tables) == 0 {
		return res, nil
	}

	tableNames := make([]string, 0, len(tables))
	for _, table := range tables {
		tableNames = append(tableNames, table.TableName)
	}
	tagQuery := l.svcCtx.DB.SelectFrom("information_schema.ins_tags").
		Select(goqu.C("table_name"), goqu.C("tag_name"), goqu.C("tag_value")).
		Where(
			goqu.C("db_name").Eq(dbName),
			goqu.C("stable_name").In(stables),
			goqu.C("table_name").In(tableNames),
			goqu.C("tag_name").In(
				"tag_station",
				"tag_link_id",
				"tag_point_id",
				"tag_binding_hash",
				"tag_device_id",
				"tag_business_type",
			),
		)
	var tagRows []pointSubtableTagRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, tagQuery, &tagRows); err != nil {
		return nil, dbError(err)
	}
	tagValues := make(map[string]map[string]string, len(tables))
	for _, row := range tagRows {
		values := tagValues[row.TableName]
		if values == nil {
			values = make(map[string]string, 6)
			tagValues[row.TableName] = values
		}
		values[row.TagName] = row.TagValue
	}

	items := make([]*iecscope.PointSubtableInfo, 0, len(tables))
	for _, table := range tables {
		values := tagValues[table.TableName]
		items = append(items, &iecscope.PointSubtableInfo{
			Table:        table.TableName,
			Stable:       table.StableName,
			PointId:      pointID,
			BindingHash:  values["tag_binding_hash"],
			StationId:    values["tag_station"],
			LinkId:       values["tag_link_id"],
			DeviceId:     values["tag_device_id"],
			BusinessType: values["tag_business_type"],
		})
	}
	res.Items = items
	return res, nil
}

// resolvePointSubtableStables 解析查询范围：指定超表时校验内置目录，空值覆盖全部内置超表。
func resolvePointSubtableStables(stable string) ([]string, error) {
	if stable != "" {
		if _, err := findSchema(stable); err != nil {
			return nil, err
		}
		return []string{stable}, nil
	}
	schemas := rawpoint.Schemas()
	stables := make([]string, 0, len(schemas))
	for _, schema := range schemas {
		stables = append(stables, schema.Stable)
	}
	return stables, nil
}

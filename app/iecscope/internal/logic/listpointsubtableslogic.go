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
	"github.com/zeromicro/go-zero/core/mr"
)

const (
	// defaultPointSubtablePageSize / maxPointSubtablePageSize 历史指纹子表分页默认值与上限。
	defaultPointSubtablePageSize = 20
	maxPointSubtablePageSize     = 200
)

type pointSubtableCountRow struct {
	Cnt int64 `db:"cnt"`
}

type pointSubtablePageRow struct {
	TableName  string `db:"table_name"`
	StableName string `db:"stable_name"`
	CreateTime any    `db:"create_time"`
	Uid        any    `db:"uid"`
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
// 不扫描业务数据；stable 为空时在内置超表范围内查询，返回结果按子表创建时间倒序（新建在最前）分页。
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
	likePattern := buildPointSubtableLikePattern(pointID)

	// 先查时序库真实子表元数据，再补齐标签值；即使个别子表缺失 tag 记录也仍能进入列表。
	countQuery := l.svcCtx.DB.SelectFrom("information_schema.ins_tables").
		Select(goqu.L("COUNT(*)").As("cnt")).
		Where(
			goqu.C("db_name").Eq(dbName),
			goqu.C("stable_name").In(stables),
			goqu.C("table_name").Like(likePattern),
		)
	// 排序与分页在 SQL 中按真实创建时间完成，避免应用层排序后再切片导致翻页顺序漂移。
	pageQuery := l.svcCtx.DB.SelectFrom("information_schema.ins_tables").
		Select(goqu.C("table_name"), goqu.C("stable_name"), goqu.C("create_time"), goqu.C("uid")).
		Where(
			goqu.C("db_name").Eq(dbName),
			goqu.C("stable_name").In(stables),
			goqu.C("table_name").Like(likePattern),
		).
		Order(
			goqu.C("create_time").Desc(),
			goqu.C("uid").Desc(),
			goqu.C("stable_name").Asc(),
			goqu.C("table_name").Asc(),
		).
		Limit(uint(pageSize)).
		Offset(uint(offset))

	var (
		total    int64
		pageRows []pointSubtablePageRow
	)
	if err := mr.Finish(
		func() error {
			var countRows []pointSubtableCountRow
			if err := l.svcCtx.DB.ScanStructs(l.ctx, countQuery, &countRows); err != nil {
				return err
			}
			if len(countRows) > 0 {
				total = countRows[0].Cnt
			}
			return nil
		},
		func() error {
			return l.svcCtx.DB.ScanStructs(l.ctx, pageQuery, &pageRows)
		},
	); err != nil {
		return nil, dbError(err)
	}
	res := &iecscope.ListPointSubtablesRes{
		Items: []*iecscope.PointSubtableInfo{},
		Total: total,
	}
	if total == 0 || int64(offset) >= total {
		return res, nil
	}
	if len(pageRows) == 0 {
		return res, nil
	}

	pageTableNames := make([]string, 0, len(pageRows))
	for _, row := range pageRows {
		pageTableNames = append(pageTableNames, row.TableName)
	}
	tagRows, err := l.loadPointSubtableTags(stables, pageTableNames)
	if err != nil {
		return nil, dbError(err)
	}
	tagValues := make(map[string]map[string]string, len(pageRows))
	for _, row := range tagRows {
		values := tagValues[row.TableName]
		if values == nil {
			values = make(map[string]string, 6)
			tagValues[row.TableName] = values
		}
		values[row.TagName] = row.TagValue
	}

	items := make([]*iecscope.PointSubtableInfo, 0, len(pageRows))
	for _, row := range pageRows {
		values := tagValues[row.TableName]
		bindingHash := values["tag_binding_hash"]
		if bindingHash == "" {
			bindingHash = bindingHashFromPointSubtableName(row.TableName)
		}
		items = append(items, &iecscope.PointSubtableInfo{
			Table:        row.TableName,
			Stable:       row.StableName,
			PointId:      pointID,
			BindingHash:  bindingHash,
			StationId:    values["tag_station"],
			LinkId:       values["tag_link_id"],
			DeviceId:     values["tag_device_id"],
			BusinessType: values["tag_business_type"],
		})
	}
	res.Items = items
	return res, nil
}

// buildPointSubtableLikePattern 构造按子表名匹配点位的前后缀模式：
// 子表名格式为 <prefix>_<pointID>_<bindingHash>，转义 LIKE 通配符下划线，避免点位下标误匹配。
func buildPointSubtableLikePattern(pointID string) string {
	escaped := strings.ReplaceAll(pointID, "_", "\\_")
	return "%\\_" + escaped + "\\_%"
}

// bindingHashFromPointSubtableName 在子表 tag 缺失时从子表名末尾兜底解析绑定指纹。
func bindingHashFromPointSubtableName(table string) string {
	idx := strings.LastIndex(table, "_")
	if idx < 0 {
		return ""
	}
	hash := table[idx+1:]
	if !util.ValidBindingHash(hash) {
		return ""
	}
	return hash
}

// loadPointSubtableTags 用单条 IN 查询批量补齐当前页子表的标签值。
func (l *ListPointSubtablesLogic) loadPointSubtableTags(stables, tableNames []string) ([]pointSubtableTagRow, error) {
	tagQuery := l.svcCtx.DB.SelectFrom("information_schema.ins_tags").
		Select(goqu.C("table_name"), goqu.C("tag_name"), goqu.C("tag_value")).
		Where(
			goqu.C("db_name").Eq(l.svcCtx.DB.DBName()),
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
	var rows []pointSubtableTagRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, tagQuery, &rows); err != nil {
		return nil, err
	}
	return rows, nil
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

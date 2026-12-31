package logic

import (
	"context"
	"fmt"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

type subtableTagRow struct {
	TagName  string `db:"tag_name"`
	TagValue string `db:"tag_value"`
}

// DescribePointSubtableLogic 点位子表结构与标签查询。
type DescribePointSubtableLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDescribePointSubtableLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DescribePointSubtableLogic {
	return &DescribePointSubtableLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DescribePointSubtable 返回点位子表是否存在、标签当前值及 CREATE TABLE DDL。
// 子表尚未落库时按 existed=false 返回期望子表名，不报错。
func (l *DescribePointSubtableLogic) DescribePointSubtable(in *iecscope.DescribePointSubtableReq) (*iecscope.DescribePointSubtableRes, error) {
	stable := strings.TrimSpace(in.GetStable())
	if stable == "" {
		return nil, paramMissing("stable 不能为空")
	}
	schema, err := findSchema(stable)
	if err != nil {
		return nil, err
	}
	pointID := strings.TrimSpace(in.GetPointId())
	if pointID == "" {
		return nil, paramMissing("point_id 不能为空")
	}
	if !util.ValidPointID(pointID) {
		return nil, paramInvalid("point_id 不合法: %s", pointID)
	}
	bindingHash := strings.TrimSpace(in.GetBindingHash())
	if bindingHash == "" {
		return nil, paramMissing("binding_hash 不能为空")
	}
	if !util.ValidBindingHash(bindingHash) {
		return nil, paramInvalid("binding_hash 不合法: %s", bindingHash)
	}
	table, ok := rawpoint.PointTable(stable, pointID, bindingHash)
	if !ok {
		return nil, paramInvalid("point_id 或 binding_hash 不合法")
	}

	res := &iecscope.DescribePointSubtableRes{
		Database: l.svcCtx.DB.DBName(),
		Stable:   stable,
		PointId:  pointID,
		Table:    table,
	}
	existed, err := l.svcCtx.DB.SubtableExists(l.ctx, stable, table)
	if err != nil {
		return nil, dbError(err)
	}
	if !existed {
		return res, nil
	}
	res.Existed = true
	tags, err := l.loadTags(stable, table, schema)
	if err != nil {
		return nil, dbError(err)
	}
	res.Tags = tags
	res.Ddl = l.loadSubtableDDL(table)
	return res, nil
}

// loadTags 按超表标签定义顺序回填子表当前标签值。
func (l *DescribePointSubtableLogic) loadTags(stable, table string, schema tsdbx.Schema) ([]*iecscope.SubtableTag, error) {
	query := l.svcCtx.DB.SelectFrom("information_schema.ins_tags").
		Select(goqu.C("tag_name"), goqu.C("tag_value")).
		Where(
			goqu.C("db_name").Eq(l.svcCtx.DB.DBName()),
			goqu.C("stable_name").Eq(stable),
			goqu.C("table_name").Eq(table),
		)
	var rows []subtableTagRow
	if err := l.svcCtx.DB.ScanStructs(l.ctx, query, &rows); err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.TagName] = row.TagValue
	}
	tags := make([]*iecscope.SubtableTag, 0, len(schema.Tags))
	for _, column := range schema.Tags {
		tags = append(tags, &iecscope.SubtableTag{
			Name:    column.Name,
			Value:   values[column.Name],
			Comment: column.Comment,
		})
	}
	return tags, nil
}

// loadSubtableDDL 读取子表 CREATE TABLE 语句；失败降级为空串。
func (l *DescribePointSubtableLogic) loadSubtableDDL(table string) string {
	statements := []string{
		fmt.Sprintf("SHOW CREATE TABLE `%s`", table),
		fmt.Sprintf("SHOW CREATE TABLE `%s`.`%s`", l.svcCtx.DB.DBName(), table),
	}
	ctx, cancel := context.WithTimeout(l.ctx, describeDDLTimeout)
	defer cancel()
	for _, statement := range statements {
		rows, err := l.svcCtx.DB.QuerySQL(ctx, statement)
		if err != nil {
			l.Infof("describe point subtable | DDL 查询失败，尝试下一条 statement=%s err=%v", statement, err)
			continue
		}
		if ddl := pickDDLValue(rows); ddl != "" {
			return ddl
		}
	}
	return ""
}

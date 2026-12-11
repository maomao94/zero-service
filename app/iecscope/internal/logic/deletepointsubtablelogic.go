package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/rawpoint"

	"github.com/zeromicro/go-zero/core/logx"
)

// DeletePointSubtableLogic 点位子表删除。
type DeletePointSubtableLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewDeletePointSubtableLogic 创建点位子表删除。
func NewDeletePointSubtableLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeletePointSubtableLogic {
	return &DeletePointSubtableLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeletePointSubtable 按超表名 + point_id 删除单个子表。
//
// 子表名由 rawpoint 统一生成：<超表前缀>_<point_id>，例如 iec_single_point 下
// point_id=h1_1_9001 对应 sp_h1_1_9001。只允许删除内置超表目录中的子表，
// 表不存在时按幂等成功返回 existed=false。
func (l *DeletePointSubtableLogic) DeletePointSubtable(in *iecscope.DeletePointSubtableReq) (*iecscope.DeletePointSubtableRes, error) {
	stable := strings.TrimSpace(in.GetStable())
	if stable == "" {
		return nil, paramMissing("stable 不能为空")
	}
	if _, err := findSchema(stable); err != nil {
		return nil, err
	}
	pointID := strings.TrimSpace(in.GetPointId())
	if pointID == "" {
		return nil, paramMissing("point_id 不能为空")
	}
	table, ok := rawpoint.PointTable(stable, pointID)
	if !ok {
		return nil, paramInvalid("point_id 不合法: %s", pointID)
	}

	existed, err := pointSubtableExists(l.ctx, l.svcCtx.DB, stable, table)
	if err != nil {
		return nil, dbError(err)
	}
	if existed {
		statement, err := buildDropTableStatement(l.svcCtx.DB.DBName(), table)
		if err != nil {
			return nil, err
		}
		if _, err := l.svcCtx.DB.ExecSQL(l.ctx, statement); err != nil {
			return nil, dbMutationError(err)
		}
	}
	l.Infof("drop point subtable | stable=%s pointId=%s table=%s existed=%v", stable, pointID, table, existed)
	return &iecscope.DeletePointSubtableRes{
		Stable:  stable,
		PointId: pointID,
		Table:   table,
		Existed: existed,
	}, nil
}

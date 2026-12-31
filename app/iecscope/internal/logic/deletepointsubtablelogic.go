package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/iec104/util"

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

// DeletePointSubtable 按超表名 + point_id + 绑定指纹删除单个子表。
//
// 子表名由 rawpoint 统一生成：<超表前缀>_<point_id>_<binding_hash>；binding_hash
// 必填，用于定位具体绑定版本子表。只允许删除内置超表目录中的子表，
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

	existed, err := l.svcCtx.DB.SubtableExists(l.ctx, stable, table)
	if err != nil {
		return nil, dbError(err)
	}
	if existed {
		if err := l.svcCtx.DB.DropTable(l.ctx, table); err != nil {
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

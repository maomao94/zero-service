package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListImportTasksLogic 分页查询台账导入任务。
type ListImportTasksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListImportTasksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListImportTasksLogic {
	return &ListImportTasksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListImportTasks 按创建时间倒序分页返回导入任务状态与结果。
func (l *ListImportTasksLogic) ListImportTasks(in *iecscope.ListImportTasksReq) (*iecscope.ListImportTasksRes, error) {
	pageSize, err := normalizePageSize(in.GetPageSize(), 20, 100)
	if err != nil {
		return nil, err
	}
	pageNum := int64(in.GetPageNum())
	if pageNum <= 0 {
		pageNum = 1
	}
	if l.svcCtx == nil || l.svcCtx.ImportTaskStore == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "导入中心未初始化")
	}
	filter := model.ImportTaskFilter{}
	if in.GetLedgerType() != LedgerType_LEDGER_TYPE_UNSPECIFIED {
		value, ok := ledgerTypeFromPb(in.GetLedgerType())
		if !ok {
			return nil, paramInvalid("ledgerType 不合法")
		}
		filter.LedgerType = value
	}
	if statuses := in.GetStatuses(); len(statuses) > 0 {
		values := make([]string, 0, len(statuses))
		for _, status := range statuses {
			value, ok := importStatusFromFilterValue(status)
			if !ok {
				return nil, paramInvalid("statuses 不合法")
			}
			values = append(values, value)
		}
		filter.Statuses = values
	}
	tasks, total, err := l.svcCtx.ImportTaskStore.List(l.ctx, filter, pageNum, int64(pageSize))
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询导入任务失败")
	}
	items := make([]*iecscope.ImportTaskItem, 0, len(tasks))
	for i := range tasks {
		items = append(items, toPbImportTask(&tasks[i]))
	}
	return &iecscope.ListImportTasksRes{
		Items:    items,
		Total:    total,
		PageNum:  pageNum,
		PageSize: int64(pageSize),
	}, nil
}

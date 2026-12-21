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

// ListExportTasksLogic 分页查询台账导出任务。
type ListExportTasksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListExportTasksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListExportTasksLogic {
	return &ListExportTasksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListExportTasks 按创建时间倒序分页返回导出任务状态、进度与文件信息。
func (l *ListExportTasksLogic) ListExportTasks(in *iecscope.ListExportTasksReq) (*iecscope.ListExportTasksRes, error) {
	pageSize, err := normalizePageSize(in.GetPageSize(), 20, 100)
	if err != nil {
		return nil, err
	}
	pageNum := int64(in.GetPageNum())
	if pageNum <= 0 {
		pageNum = 1
	}
	if l.svcCtx == nil || l.svcCtx.ExportTaskStore == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "下载中心未初始化")
	}
	filter := model.ExportTaskFilter{}
	if in.GetLedgerType() != iecscope.LedgerType_LEDGER_TYPE_UNSPECIFIED {
		value, ok := ledgerTypeFromPb(in.GetLedgerType())
		if !ok {
			return nil, paramInvalid("ledgerType 不合法")
		}
		filter.LedgerType = value
	}
	if in.GetStatus() != iecscope.ExportTaskStatus_EXPORT_TASK_STATUS_UNSPECIFIED {
		value, ok := exportStatusFromPb(in.GetStatus())
		if !ok {
			return nil, paramInvalid("status 不合法")
		}
		filter.Status = value
	}
	tasks, total, err := l.svcCtx.ExportTaskStore.List(l.ctx, filter, pageNum, int64(pageSize))
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询导出任务失败")
	}
	items := make([]*iecscope.ExportTaskItem, 0, len(tasks))
	for i := range tasks {
		items = append(items, toPbExportTask(&tasks[i]))
	}
	return &iecscope.ListExportTasksRes{
		Items:    items,
		Total:    total,
		PageNum:  pageNum,
		PageSize: int64(pageSize),
	}, nil
}

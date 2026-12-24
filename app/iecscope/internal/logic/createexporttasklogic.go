package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/exporter"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/taskx"
	"zero-service/common/tool"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// CreateExportTaskLogic 创建台账异步导出任务。
type CreateExportTaskLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateExportTaskLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateExportTaskLogic {
	return &CreateExportTaskLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateExportTask 校验台账类型与导出格式，落地待处理任务并提交后台并发池执行。
func (l *CreateExportTaskLogic) CreateExportTask(in *iecscope.CreateExportTaskReq) (*iecscope.CreateExportTaskRes, error) {
	ledgerType, ok := ledgerTypeFromPb(in.GetLedgerType())
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "ledgerType 必须为 DEVICE 或 POINT")
	}
	format, ok := exportFormatFromPb(in.GetFormat())
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "format 不合法")
	}
	filter, err := exportFilterFromPb(in.GetFilter())
	if err != nil {
		return nil, err
	}
	// 点表体量大，按场站维度导出，避免全局导出触发导出行数上限。
	if ledgerType == model.ImportLedgerTypePoint && strings.TrimSpace(filter.Station) == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "点表台账导出必须选择场站")
	}
	if l.svcCtx == nil || l.svcCtx.ExportTaskStore == nil || l.svcCtx.ExportManager == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "下载中心未初始化")
	}
	filterJSON, err := filter.Encode()
	if err != nil {
		l.Errorf("encode export filter failed: %v", err)
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "导出筛选条件不合法")
	}
	taskID, err := tool.SimpleUUID()
	if err != nil {
		l.Errorf("generate export task id failed: %v", err)
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "创建导出任务失败")
	}
	operator := currentOperator(l.ctx)
	task := &model.IecExportTask{
		CreateUser: operator,
		UpdateUser: operator,
		LedgerType: ledgerType,
		Format:     format,
		FileName:   exporter.BuildExportFileName(ledgerType, format, filter.Station, taskID, time.Now()),
		FilterJSON: filterJSON,
		Status:     model.ExportTaskStatusPending,
	}
	task.Id = taskID
	if err := l.svcCtx.ExportTaskStore.Create(l.ctx, task); err != nil {
		l.Errorf("create export task failed type=%s format=%s: %v", ledgerType, format, err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "创建导出任务失败")
	}
	taskLogCtx := logx.ContextWithFields(l.ctx,
		logx.Field("task_id", task.Id),
		logx.Field("ledger_type", ledgerType),
		logx.Field("format", format),
	)
	if err := l.svcCtx.ExportManager.Enqueue(task.Id); err != nil {
		message := "导出任务启动失败，请稍后重试"
		if errors.Is(err, taskx.ErrPoolFull) {
			message = fmt.Sprintf("当前导出任务并发数已达上限（%d 个），任务已记录为失败，请稍后再创建导出任务", l.svcCtx.Config.Export.EffectiveMaxConcurrent())
		}
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
		finishErr := l.svcCtx.ExportTaskStore.Finish(finishCtx, task.Id, model.ExportTaskResult{
			Status:       model.ExportTaskStatusFailed,
			UpdateUser:   operator,
			ErrorMessage: message,
		})
		finishCancel()
		if finishErr != nil {
			logx.WithContext(taskLogCtx).Errorf("mark enqueue-failed export task failed: %v", finishErr)
		}
		logx.WithContext(taskLogCtx).Errorf("enqueue export task failed: %v", err)
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "%s", message)
	}
	logx.WithContext(taskLogCtx).Infof("export task created operator=%q", operator)
	return &iecscope.CreateExportTaskRes{Task: toPbExportTask(task)}, nil
}

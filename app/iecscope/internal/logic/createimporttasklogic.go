package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/taskx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// CreateImportTaskLogic 创建台账异步导入任务。
type CreateImportTaskLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateImportTaskLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateImportTaskLogic {
	return &CreateImportTaskLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateImportTask 校验下载地址与台账类型，落地待处理任务并提交后台并发池执行。
func (l *CreateImportTaskLogic) CreateImportTask(in *iecscope.CreateImportTaskReq) (*iecscope.CreateImportTaskRes, error) {
	rawURL := strings.TrimSpace(in.GetUrl())
	if rawURL == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "url 不能为空")
	}
	ledgerType, ok := ledgerTypeFromPb(in.GetLedgerType())
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "ledgerType 必须为 DEVICE 或 POINT")
	}
	fileName := normalizeImportFileName(in.GetFileName())
	if fileName == "" {
		fileName = deriveImportFileName(rawURL)
	}
	if fileName == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "fileName 不能为空且无法从 url 解析文件名")
	}
	if utf8.RuneCountInString(fileName) > 255 {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "fileName 长度不能超过 255 个字符")
	}
	if l.svcCtx == nil || l.svcCtx.ImportTaskStore == nil || l.svcCtx.ImportManager == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "导入中心未初始化")
	}
	resolvedURL, err := l.svcCtx.ImportManager.ResolveDownloadURL(rawURL)
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "%s", err.Error())
	}

	operator := currentOperator(l.ctx)
	task := &model.IecImportTask{
		CreateUser: operator,
		UpdateUser: operator,
		LedgerType: ledgerType,
		FileName:   fileName,
		FileUrl:    resolvedURL,
		Status:     model.ImportTaskStatusPending,
	}
	if err := l.svcCtx.ImportTaskStore.Create(l.ctx, task); err != nil {
		l.Errorf("create import task failed type=%s file=%q: %v", ledgerType, fileName, err)
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "创建导入任务失败")
	}
	taskLogCtx := logx.ContextWithFields(l.ctx,
		logx.Field("task_id", task.Id),
		logx.Field("ledger_type", ledgerType),
		logx.Field("file_name", fileName),
	)
	if err := l.svcCtx.ImportManager.Enqueue(task.Id); err != nil {
		message := "导入任务启动失败，请稍后重试"
		if errors.Is(err, taskx.ErrPoolFull) {
			message = fmt.Sprintf("当前导入任务并发数已达上限（%d 个），任务已记录为失败，请稍后再创建导入任务", l.svcCtx.Config.Import.EffectiveMaxConcurrent())
		}
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
		finishErr := l.svcCtx.ImportTaskStore.Finish(finishCtx, task.Id, model.ImportTaskResult{
			Status:       model.ImportTaskStatusFailed,
			UpdateUser:   operator,
			ErrorMessage: message,
		})
		finishCancel()
		if finishErr != nil {
			logx.WithContext(taskLogCtx).Errorf("mark enqueue-failed import task failed: %v", finishErr)
		}
		logx.WithContext(taskLogCtx).Errorf("enqueue import task failed: %v", err)
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "%s", message)
	}
	logx.WithContext(taskLogCtx).Infof("import task created operator=%q", operator)
	return &iecscope.CreateImportTaskRes{Task: toPbImportTask(task)}, nil
}

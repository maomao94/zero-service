package logic

import (
	"context"
	"strings"
	"unicode/utf8"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/authctx"
	"zero-service/common/errx"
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

// CreateImportTask 校验下载地址与台账类型，落地待处理任务并唤醒后台 worker。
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
	appID := strings.TrimSpace(authctx.GetAppID(l.ctx))
	task := &model.IecImportTask{
		CreateUser:     operator,
		UpdateUser:     operator,
		AppID:          appID,
		LedgerType:     ledgerType,
		FileName:       fileName,
		FileUrl:        resolvedURL,
		SourceFilePath: model.NullableString(extractImportSourceFilePath(rawURL, resolvedURL, appID)),
		Status:         model.ImportTaskStatusPending,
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
	if !l.svcCtx.ImportManager.Enqueue(task.Id) {
		finishErr := l.svcCtx.ImportTaskStore.Finish(l.ctx, task.Id, model.ImportTaskResult{
			Status:       model.ImportTaskStatusFailed,
			UpdateUser:   operator,
			ErrorMessage: "当前导入任务队列已满，请稍后重试",
		})
		if finishErr != nil {
			logx.WithContext(taskLogCtx).Errorf("mark queue-full import task failed: %v", finishErr)
		}
		logx.WithContext(taskLogCtx).Errorf("enqueue import task failed, queue full")
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "当前导入任务队列已满，请稍后重试")
	}
	logx.WithContext(taskLogCtx).Infof("import task created operator=%q", operator)
	return &iecscope.CreateImportTaskRes{Task: toPbImportTask(task)}, nil
}

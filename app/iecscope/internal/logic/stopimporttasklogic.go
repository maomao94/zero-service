package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/antsx"
	"zero-service/common/errx"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/protobuf/encoding/protojson"
	"gorm.io/gorm"
)

const stopTaskBroadcastTimeout = 10 * time.Second

// StopImportTaskLogic 停止正在执行的导入任务。
type StopImportTaskLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewStopImportTaskLogic(ctx context.Context, svcCtx *svc.ServiceContext) *StopImportTaskLogic {
	return &StopImportTaskLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// StopImportTask 优先停止本实例任务；任务不在本实例时通过 MQTT 广播按 taskId 路由到所属实例并等待 ack。
func (l *StopImportTaskLogic) StopImportTask(in *iecscope.StopImportTaskReq) (*iecscope.StopImportTaskRes, error) {
	taskID := strings.TrimSpace(in.GetId())
	if taskID == "" {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "id 不能为空")
	}
	if l.svcCtx == nil || l.svcCtx.ImportTaskStore == nil || l.svcCtx.ImportManager == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "导入中心未初始化")
	}
	task, err := l.svcCtx.ImportTaskStore.FindOne(l.ctx, taskID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "导入任务不存在")
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询导入任务失败")
	}
	if task.Status != model.ImportTaskStatusPending && task.Status != model.ImportTaskStatusRunning {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ_STATE, "任务当前状态不可停止")
	}

	handled, stopErr := l.svcCtx.ImportManager.StopTask(l.ctx, taskID)
	if stopErr != nil {
		code := extproto.Code__1_00_TIMEOUT
		if errors.Is(stopErr, context.Canceled) {
			code = extproto.Code__1_00_CANCELED
		}
		return nil, errx.NewErrorByPbCodeWrap(code, stopErr, "停止导入任务超时，请稍后重试")
	}
	if !handled {
		if l.svcCtx.Broadcaster == nil {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_INTERNAL, "停止广播组件未初始化")
		}
		payload, err := protojson.Marshal(&iecscope.StopImportTaskReq{Id: taskID})
		if err != nil {
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_INTERNAL, err, "编码停止请求失败")
		}
		if _, err := l.svcCtx.Broadcaster.BroadcastReply(
			l.ctx,
			iecscope.IecScope_StopImportTask_FullMethodName,
			payload,
			stopTaskBroadcastTimeout,
		); err != nil {
			if errors.Is(err, antsx.ErrReplyExpired) {
				return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ_STATE, "未找到运行该任务的实例，任务可能已结束或所属实例已离线")
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_TIMEOUT, err, "广播停止导入任务超时，请稍后重试")
			}
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_RPC, err, "广播停止导入任务失败")
		}
	}
	updated, err := l.svcCtx.ImportTaskStore.FindOne(l.ctx, taskID)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询导入任务失败")
	}
	logx.WithContext(l.ctx).Infof("import task stopped task_id=%s status=%s", updated.Id, updated.Status)
	return &iecscope.StopImportTaskRes{Task: toPbImportTask(updated)}, nil
}

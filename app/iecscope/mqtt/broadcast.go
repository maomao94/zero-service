package mqtt

import (
	"context"
	"errors"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/mqttx/broadcast"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/protobuf/encoding/protojson"
)

// ImportTaskStopper 导入任务本地停止能力（按 taskID 取消当前实例运行中的任务并等待收尾）。
type ImportTaskStopper interface {
	StopTask(ctx context.Context, taskID string) (bool, error)
}

// ExportTaskStopper 导出任务本地停止能力（按 taskID 取消当前实例运行中的任务并等待收尾）。
type ExportTaskStopper interface {
	StopTask(ctx context.Context, taskID string) (bool, error)
}

// Broadcast 任务停止集群广播执行器：payload 为 StopImportTaskReq / StopExportTaskReq 的 protojson，
// 仅持有该任务的实例执行本地停止并等待收尾后回 ack，非持有实例返回 broadcast.ErrSkipAck 不回 ack，
// 避免多实例部署下停止请求命中非任务所属实例时出现虚假成功。
// 消费分发骨架（反序列化、防回环、ack 回发、errorKind 归一）由 common/mqttx/broadcast 提供。
type Broadcast struct {
	importStopper ImportTaskStopper
	exportStopper ExportTaskStopper
}

func NewBroadcast(importStopper ImportTaskStopper, exportStopper ExportTaskStopper) *Broadcast {
	return &Broadcast{
		importStopper: importStopper,
		exportStopper: exportStopper,
	}
}

// RegisterExecutors 注册导入/导出任务停止执行器到 Broadcaster。
func (b *Broadcast) RegisterExecutors(bc broadcast.Broadcaster) {
	if bc == nil {
		return
	}
	bc.AddExecutor(iecscope.IecScope_StopImportTask_FullMethodName, b.stopImportTask)
	bc.AddExecutor(iecscope.IecScope_StopExportTask_FullMethodName, b.stopExportTask)
}

func (b *Broadcast) stopImportTask(ctx context.Context, method string, payload []byte) ([]byte, error) {
	in := &iecscope.StopImportTaskReq{}
	if err := protojson.Unmarshal(payload, in); err != nil {
		logx.WithContext(ctx).Errorw("import task mqtt broadcast stop decode failed",
			logx.Field("method", method),
			logx.Field("error", err),
		)
		return nil, err
	}
	if b.importStopper == nil {
		return nil, errors.New("import task manager is nil")
	}
	handled, err := b.importStopper.StopTask(ctx, in.GetId())
	if err != nil {
		return nil, err
	}
	if !handled {
		logx.WithContext(ctx).Debugw("import task mqtt broadcast stop not found on this node",
			logx.Field("task_id", in.GetId()),
		)
		return nil, broadcast.ErrSkipAck
	}
	logx.WithContext(ctx).Infof("import task mqtt broadcast stop accepted task_id=%s", in.GetId())
	return protojson.Marshal(&iecscope.StopImportTaskRes{})
}

func (b *Broadcast) stopExportTask(ctx context.Context, method string, payload []byte) ([]byte, error) {
	in := &iecscope.StopExportTaskReq{}
	if err := protojson.Unmarshal(payload, in); err != nil {
		logx.WithContext(ctx).Errorw("export task mqtt broadcast stop decode failed",
			logx.Field("method", method),
			logx.Field("error", err),
		)
		return nil, err
	}
	if b.exportStopper == nil {
		return nil, errors.New("export task manager is nil")
	}
	handled, err := b.exportStopper.StopTask(ctx, in.GetId())
	if err != nil {
		return nil, err
	}
	if !handled {
		logx.WithContext(ctx).Debugw("export task mqtt broadcast stop not found on this node",
			logx.Field("task_id", in.GetId()),
		)
		return nil, broadcast.ErrSkipAck
	}
	logx.WithContext(ctx).Infof("export task mqtt broadcast stop accepted task_id=%s", in.GetId())
	return protojson.Marshal(&iecscope.StopExportTaskRes{})
}

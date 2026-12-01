package logic

import (
	"context"
	"zero-service/common/carbonx"
	"zero-service/common/iec104/rawpoint"
	"zero-service/facade/streamevent/internal/svc"
	"zero-service/facade/streamevent/streamevent"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/timex"
)

type PushChunkAsduLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPushChunkAsduLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PushChunkAsduLogic {
	return &PushChunkAsduLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// PushChunkAsdu 接收一批 ASDU，转换为时序库原始数据点后批量入库。
//
// 点位按子表分组合并多行 INSERT，同一子表串行写入，保证同一点位的落库顺序；
// 单条消息解析失败只计入 ignored，不影响同批其余消息。
func (l *PushChunkAsduLogic) PushChunkAsdu(in *streamevent.PushChunkAsduReq) (*streamevent.PushChunkAsduRes, error) {
	startTime := timex.Now()
	reqID := carbonx.NowUnixMicro()
	ctx := logx.WithFields(context.WithValue(l.ctx, "taos_req_id", reqID), logx.Field("taosReqId", reqID))

	if l.svcCtx.Tsdb == nil {
		l.WithContext(ctx).Errorf("tsdb writer is not initialized")
		return &streamevent.PushChunkAsduRes{}, nil
	}

	points, ignored := rawpoint.FromMsgBodyBatch(in.MsgBody)
	inserted, err := l.svcCtx.Tsdb.Write(ctx, points)
	if err != nil {
		l.WithContext(ctx).WithFields(
			logx.Field("tId", in.TId),
			logx.Field("received", len(in.MsgBody)),
			logx.Field("ignored", ignored),
			logx.Field("inserted", inserted),
		).Errorf("batch insert failed | 批量入库失败, error: %v", err)
		return &streamevent.PushChunkAsduRes{}, nil
	}

	l.WithContext(ctx).WithDuration(timex.Since(startTime)).WithFields(
		logx.Field("tId", in.TId),
		logx.Field("received", len(in.MsgBody)),
		logx.Field("ignored", ignored),
		logx.Field("inserted", inserted),
	).Infof("PushChunkAsdu batch inserted | 批量入库完成")
	return &streamevent.PushChunkAsduRes{}, nil
}

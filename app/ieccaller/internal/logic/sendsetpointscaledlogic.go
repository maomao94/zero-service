package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/iec104/client"

	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
)

type SendSetpointScaledLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSendSetpointScaledLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendSetpointScaledLogic {
	return &SendSetpointScaledLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SendSetpointScaledLogic) SendSetpointScaled(in *ieccaller.SendSetpointScaledReq) (*ieccaller.SendSetpointScaledRes, error) {
	cli, err := l.svcCtx.ClientManager.GetClientOrNil(in.Host, int(in.Port))
	if err != nil {
		return nil, wrapIecClientLookupError(err)
	}
	if cli == nil && l.svcCtx.IsBroadcast() {
		var res ieccaller.SendSetpointScaledRes
		err = l.svcCtx.PushPbBroadcastWithAck(l.ctx, ieccaller.IecCaller_SendSetpointScaled_FullMethodName, in, &res)
		if err != nil {
			return nil, wrapIecAckError(err, "IEC命令集群执行失败")
		}
		return &res, nil
	} else if cli != nil {
		ack, err := cli.SendSetpointScaledCmd(l.ctx, uint16(in.Coa), asdu.InfoObjAddr(in.Ioa), int16(in.Value), in.WithTime, client.WithAck())
		if err != nil {
			return nil, wrapIecAckError(err, "IEC发送标度化设点命令失败")
		}
		value, err := ackInt16Value(ack.Value)
		if err != nil {
			return nil, wrapIecAckError(err, "IEC标度化设点ACK解析失败")
		}
		return &ieccaller.SendSetpointScaledRes{Value: int32(value)}, nil
	}
	return nil, newIecClientNotFoundError(in.Host, in.Port)
}

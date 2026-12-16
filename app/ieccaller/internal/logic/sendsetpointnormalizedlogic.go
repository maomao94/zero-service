package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/iec104/client"

	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
)

type SendSetpointNormalizedLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSendSetpointNormalizedLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendSetpointNormalizedLogic {
	return &SendSetpointNormalizedLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SendSetpointNormalizedLogic) SendSetpointNormalized(in *ieccaller.SendSetpointNormalizedReq) (*ieccaller.SendSetpointNormalizedRes, error) {
	cli, err := l.svcCtx.ClientManager.GetClientOrNil(in.Host, int(in.Port))
	if err != nil {
		return nil, wrapIecClientLookupError(err)
	}
	if cli == nil && l.svcCtx.IsBroadcast() {
		var res ieccaller.SendSetpointNormalizedRes
		err = l.svcCtx.PushPbBroadcastWithAck(l.ctx, ieccaller.IecCaller_SendSetpointNormalized_FullMethodName, in, &res)
		if err != nil {
			return nil, wrapIecAckError(err, "IEC命令集群执行失败")
		}
		return &res, nil
	} else if cli != nil {
		ack, err := cli.SendSetpointNormalizedCmd(l.ctx, uint16(in.Coa), asdu.InfoObjAddr(in.Ioa), int16(in.Value), in.WithTime, client.WithAck())
		if err != nil {
			return nil, wrapIecAckError(err, "IEC发送归一化设点命令失败")
		}
		value, err := ackSetpointNormalizedValue(ack.Value)
		if err != nil {
			return nil, wrapIecAckError(err, "IEC归一化设点ACK解析失败")
		}
		return &ieccaller.SendSetpointNormalizedRes{Value: int32(value)}, nil
	}
	return nil, newIecClientNotFoundError(in.Host, in.Port)
}

package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/iec104/client"

	"github.com/wendy512/go-iecp5/asdu"
	"github.com/zeromicro/go-zero/core/logx"
)

type SendBitstringCommandLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSendBitstringCommandLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendBitstringCommandLogic {
	return &SendBitstringCommandLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SendBitstringCommandLogic) SendBitstringCommand(in *ieccaller.SendBitstringCommandReq) (*ieccaller.SendBitstringCommandRes, error) {
	cli, err := l.svcCtx.ClientManager.GetClientOrNil(in.Host, int(in.Port))
	if err != nil {
		return nil, wrapIecClientLookupError(err)
	}
	if cli == nil && l.svcCtx.IsBroadcast() {
		var res ieccaller.SendBitstringCommandRes
		err = l.svcCtx.PushPbBroadcastWithAck(l.ctx, ieccaller.IecCaller_SendBitstringCommand_FullMethodName, in, &res)
		if err != nil {
			return nil, wrapIecAckError(err, "IEC命令集群执行失败")
		}
		return &res, nil
	} else if cli != nil {
		ack, err := cli.SendBitstringCmd(l.ctx, uint16(in.Coa), asdu.InfoObjAddr(in.Ioa), uint32(in.Value), in.WithTime, client.WithAck())
		if err != nil {
			return nil, wrapIecAckError(err, "IEC发送位串命令失败")
		}
		value, err := ackUint32Value(ack.Value)
		if err != nil {
			return nil, wrapIecAckError(err, "IEC位串命令ACK解析失败")
		}
		return &ieccaller.SendBitstringCommandRes{Value: uint64(value)}, nil
	}
	return nil, newIecClientNotFoundError(in.Host, in.Port)
}

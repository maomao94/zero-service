package logic

import (
	"context"
	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type SendInterrogationCmdLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSendInterrogationCmdLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendInterrogationCmdLogic {
	return &SendInterrogationCmdLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SendInterrogationCmdLogic) SendInterrogationCmd(in *ieccaller.SendInterrogationCmdReq) (*ieccaller.SendInterrogationCmdRes, error) {
	cli, err := l.svcCtx.ClientManager.GetClientOrNil(in.Host, int(in.Port))
	if err != nil {
		return nil, wrapIecClientLookupError(err)
	}
	if cli == nil && l.svcCtx.IsBroadcast() {
		var res ieccaller.SendInterrogationCmdRes
		err = l.svcCtx.PushPbBroadcastWithAck(l.ctx, ieccaller.IecCaller_SendInterrogationCmd_FullMethodName, in, &res)
		if err != nil {
			return nil, wrapIecAckError(err, "IEC命令集群执行失败")
		}
		return &res, nil
	} else if cli != nil {
		if err = cli.SendInterrogationCmd(uint16(in.Coa)); err != nil {
			return nil, wrapIecSendError(err, in.Host, in.Port, "IEC发送总召唤失败")
		}
		return &ieccaller.SendInterrogationCmdRes{}, nil
	}
	return nil, newIecClientNotFoundError(in.Host, in.Port)
}

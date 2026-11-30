package cron

import (
	"context"

	"zero-service/app/ieccaller/internal/svc"

	"github.com/robfig/cron/v3"
	"github.com/zeromicro/go-zero/core/logx"
)

type CronService struct {
	c      *cron.Cron
	svcCtx *svc.ServiceContext
}

func NewCronService(svcCtx *svc.ServiceContext) *CronService {
	return &CronService{
		c:      cron.New(cron.WithSeconds()),
		svcCtx: svcCtx,
	}
}

func (s *CronService) Start() {
	logger := logx.WithContext(context.Background()).WithFields(logx.Field("component", "cron"))

	if len(s.svcCtx.Config.InterrogationCmdCron) > 0 {
		if _, err := s.c.AddFunc(s.svcCtx.Config.InterrogationCmdCron, func() {
			for _, serverCfg := range s.svcCtx.Config.IecServerConfig {
				cli, err := s.svcCtx.ClientManager.GetClient(serverCfg.Host, serverCfg.Port)
				if err != nil {
					logger.WithFields(
						logx.Field("host", serverCfg.Host),
						logx.Field("port", serverCfg.Port),
					).Errorf("get iec104 client failed | 获取 IEC104 客户端失败, error: %v", err)
					continue
				}
				if !cli.IsConnected() {
					continue
				}
				for _, v := range serverCfg.IcCoaList {
					if err := cli.SendInterrogationCmd(v); err != nil {
						logger.WithFields(
							logx.Field("host", serverCfg.Host),
							logx.Field("port", serverCfg.Port),
							logx.Field("coa", v),
						).Errorf("send interrogation command failed | 发送总召唤命令失败, error: %v", err)
						continue
					}
					logger.WithFields(
						logx.Field("host", serverCfg.Host),
						logx.Field("port", serverCfg.Port),
						logx.Field("coa", v),
					).Infof("interrogation command sent | 总召唤命令已发送")
				}
			}
		}); err != nil {
			logger.WithFields(
				logx.Field("cron", s.svcCtx.Config.InterrogationCmdCron),
			).Errorf("register interrogation cron failed | 注册总召唤定时任务失败, error: %v", err)
		}
	}

	if len(s.svcCtx.Config.CounterInterrogationCmd) > 0 {
		if _, err := s.c.AddFunc(s.svcCtx.Config.CounterInterrogationCmd, func() {
			for _, serverCfg := range s.svcCtx.Config.IecServerConfig {
				cli, err := s.svcCtx.ClientManager.GetClient(serverCfg.Host, serverCfg.Port)
				if err != nil {
					logger.WithFields(
						logx.Field("host", serverCfg.Host),
						logx.Field("port", serverCfg.Port),
					).Errorf("get iec104 client failed | 获取 IEC104 客户端失败, error: %v", err)
					continue
				}
				if !cli.IsConnected() {
					continue
				}
				for _, v := range serverCfg.CcCoaList {
					if err := cli.SendCounterInterrogationCmd(v); err != nil {
						logger.WithFields(
							logx.Field("host", serverCfg.Host),
							logx.Field("port", serverCfg.Port),
							logx.Field("coa", v),
						).Errorf("send counter interrogation command failed | 发送累计量召唤命令失败, error: %v", err)
						continue
					}
					logger.WithFields(
						logx.Field("host", serverCfg.Host),
						logx.Field("port", serverCfg.Port),
						logx.Field("coa", v),
					).Infof("counter interrogation command sent | 累计量召唤命令已发送")
				}
			}
		}); err != nil {
			logger.WithFields(
				logx.Field("cron", s.svcCtx.Config.CounterInterrogationCmd),
			).Errorf("register counter interrogation cron failed | 注册累计量召唤定时任务失败, error: %v", err)
		}
	}
	s.c.Start()
	logger.Infof("cron server started | 定时任务服务已启动")
}

func (s *CronService) Stop() {
	s.c.Stop()
}

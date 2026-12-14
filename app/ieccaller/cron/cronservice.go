package cron

import (
	"context"
	"fmt"
	"sync"
	"time"

	"zero-service/app/ieccaller/internal/config"
	"zero-service/app/ieccaller/internal/svc"

	"github.com/robfig/cron/v3"
	"github.com/zeromicro/go-zero/core/logx"
)

// skipLogInterval 是链路未就绪提示的最小输出间隔。
// cron 每个周期都会命中跳过分支，按周期直接打日志在秒级配置下会刷屏，这里按链路维度限流。
const skipLogInterval = time.Minute

type CronService struct {
	c      *cron.Cron
	svcCtx *svc.ServiceContext
	// skipLogAt 记录每条链路上次输出跳过提示的时间，避免链路异常期间每个周期都刷日志。
	skipLogMu sync.Mutex
	skipLogAt map[string]time.Time
}

func NewCronService(svcCtx *svc.ServiceContext) *CronService {
	return &CronService{
		c:         cron.New(cron.WithSeconds()),
		svcCtx:    svcCtx,
		skipLogAt: make(map[string]time.Time),
	}
}

// logLinkNotRunning 记录链路未就绪导致跳过命令下发的原因。
// 与库自身的连接事件日志互补：这里额外带上 connected 状态，便于区分"TCP 未连上"和
// "TCP 已连上但还没收到 STARTDT_CONFIRM"两种未就绪形态。输出按链路限流。
func (s *CronService) logLinkNotRunning(logger logx.Logger, serverCfg config.IecServerConfig, connected bool) {
	key := fmt.Sprintf("%s:%d", serverCfg.Host, serverCfg.Port)
	if !s.shouldLogSkip(key) {
		return
	}

	logger.WithFields(
		logx.Field("host", serverCfg.Host),
		logx.Field("port", serverCfg.Port),
		logx.Field("station", serverCfg.Station),
		logx.Field("connected", connected),
	).Infof("iec104 link not running, command sending skipped | IEC104 链路未就绪，已跳过命令下发")
}

// shouldLogSkip 判断该链路本次是否允许输出提示，并刷新上次输出时间。
// 同一链路在 skipLogInterval 内只允许输出一次，避免链路长时间异常时按 cron 周期刷屏。
func (s *CronService) shouldLogSkip(key string) bool {
	s.skipLogMu.Lock()
	defer s.skipLogMu.Unlock()

	if s.skipLogAt == nil {
		s.skipLogAt = make(map[string]time.Time)
	}

	now := time.Now()
	if last, ok := s.skipLogAt[key]; ok && now.Sub(last) < skipLogInterval {
		return false
	}
	s.skipLogAt[key] = now
	return true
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
				if !cli.IsRunning() {
					s.logLinkNotRunning(logger, serverCfg, cli.IsConnected())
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
				if !cli.IsRunning() {
					s.logLinkNotRunning(logger, serverCfg, cli.IsConnected())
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

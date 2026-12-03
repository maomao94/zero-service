package svc

import (
	"zero-service/app/iecscope/internal/config"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/core/logx"
)

// ServiceContext 持有查询服务运行期依赖。
//
// 查询直接使用 TDengine 查询入口；本服务只支持 TDengine，
// 与项目 IEC 104 数采链路保持一致，不再维护多时序库抽象。
type ServiceContext struct {
	Config config.Config
	DB     *tsdbx.DB
}

// NewServiceContext 创建服务上下文。
func NewServiceContext(c config.Config) *ServiceContext {
	db, err := tsdbx.NewDB(c.Tsdb)
	logx.Must(err)
	return &ServiceContext{
		Config: c,
		DB:     db,
	}
}

// Close 释放查询连接，供进程退出时统一回收。
func (s *ServiceContext) Close() {
	if s.DB != nil {
		_ = s.DB.Close()
	}
}

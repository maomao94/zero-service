package svc

import (
	"zero-service/app/iecscope/internal/config"
	"zero-service/common/tsdbx"

	"github.com/zeromicro/go-zero/core/logx"
)

// ServiceContext 持有查询服务运行期依赖。
//
// 时序库查询客户端由 tsdbx 的读抽象提供，按配置中的 Type 选择实现，
// 业务侧不直接依赖具体时序库。
type ServiceContext struct {
	Config config.Config
	Reader tsdbx.Reader
}

func NewServiceContext(c config.Config) *ServiceContext {
	reader, err := tsdbx.NewReader(c.Tsdb)
	logx.Must(err)
	return &ServiceContext{
		Config: c,
		Reader: reader,
	}
}

// Close 释放查询连接，供进程退出时统一回收。
func (s *ServiceContext) Close() {
	if s.Reader != nil {
		_ = s.Reader.Close()
	}
}

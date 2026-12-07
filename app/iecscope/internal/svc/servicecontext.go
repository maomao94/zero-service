package svc

import (
	"zero-service/app/iecscope/internal/config"
	"zero-service/common/gormx"
	"zero-service/common/tsdbx"
	"zero-service/model"

	"github.com/zeromicro/go-zero/core/logx"
)

// ServiceContext 持有查询服务运行期依赖。
//
// 查询直接使用 TDengine 查询入口；本服务只支持 TDengine，
// 与项目 IEC 104 数采链路保持一致，不再维护多时序库抽象。
// 关系库为可选项，仅业务类型字典与设备下拉使用。
type ServiceContext struct {
	Config                  config.Config
	DB                      *tsdbx.DB
	RelationDB              *gormx.DB
	BusinessTypeStore       *model.BusinessTypeStore
	DevicePointMappingStore *model.DevicePointMappingStore
	IecDeviceStore          *model.IecDeviceStore
}

// NewServiceContext 创建服务上下文。
func NewServiceContext(c config.Config) *ServiceContext {
	db, err := tsdbx.NewDB(c.Tsdb)
	logx.Must(err)
	svcCtx := &ServiceContext{
		Config: c,
		DB:     db,
	}
	if len(c.DB.DataSource) > 0 {
		relationDB := gormx.MustOpenWithConf(c.DB)
		svcCtx.RelationDB = relationDB
		svcCtx.BusinessTypeStore = model.NewBusinessTypeStore(relationDB)
		svcCtx.DevicePointMappingStore = model.NewDevicePointMappingStore(relationDB)
		svcCtx.IecDeviceStore = model.NewIecDeviceStore(relationDB)
	}
	return svcCtx
}

// Close 释放查询连接，供进程退出时统一回收。
func (s *ServiceContext) Close() {
	if s.DB != nil {
		_ = s.DB.Close()
	}
	if s.RelationDB != nil {
		if sqlDB, err := s.RelationDB.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}

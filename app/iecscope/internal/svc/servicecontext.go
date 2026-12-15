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
// 关系库为必填依赖，用于设备、点位映射、目录与业务类型字典查询。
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
	relationDB := gormx.MustOpenWithConf(c.DB)
	return &ServiceContext{
		Config:                  c,
		DB:                      db,
		RelationDB:              relationDB,
		BusinessTypeStore:       model.NewBusinessTypeStore(relationDB),
		DevicePointMappingStore: model.NewDevicePointMappingStore(relationDB),
		IecDeviceStore:          model.NewIecDeviceStore(relationDB),
	}
}

// Close 释放查询连接，供进程退出时统一回收。
func (s *ServiceContext) Close() {
	_ = s.DB.Close()
	if sqlDB, err := s.RelationDB.DB.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

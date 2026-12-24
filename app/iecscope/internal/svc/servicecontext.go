package svc

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/iecscope/internal/config"
	"zero-service/app/iecscope/internal/exporter"
	"zero-service/app/iecscope/internal/importer"
	"zero-service/app/iecscope/internal/tagsync"
	iecmqtt "zero-service/app/iecscope/mqtt"
	"zero-service/common/gormx"
	"zero-service/common/grpcx"
	"zero-service/common/mqttx"
	"zero-service/common/mqttx/broadcast"
	"zero-service/common/tool"
	"zero-service/common/tsdbx"
	"zero-service/model"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
)

type iecCallerCacheClearer struct {
	client ieccaller.IecCallerClient
}

func (c *iecCallerCacheClearer) ClearPointMappingCache(ctx context.Context, req *ieccaller.ClearPointMappingCacheReq) error {
	_, err := c.client.ClearPointMappingCache(ctx, req)
	return err
}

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
	PointTagSyncer          *tagsync.Syncer
	IecCallerClient         ieccaller.IecCallerClient
	IecLinkStore            *model.IecLinkStore
	IecDeviceStore          *model.IecDeviceStore
	ImportTaskStore         *model.IecImportTaskStore
	ImportManager           *importer.Manager
	ExportTaskStore         *model.IecExportTaskStore
	ExportManager           *exporter.Manager
	MqttClient              mqttx.Client
	Broadcaster             broadcast.Broadcaster
	BroadcastInstanceID     string
}

// NewServiceContext 创建服务上下文。
func NewServiceContext(c config.Config) *ServiceContext {
	logx.Must(logx.SetUp(c.Log))
	db, err := tsdbx.NewDB(c.Tsdb)
	logx.Must(err)
	relationDB := gormx.MustOpenWithConf(c.DB)
	if c.Mode == service.DevMode || c.Mode == service.TestMode {
		relationDB.MustAutoMigrate(&model.IecImportTask{}, &model.IecExportTask{}, &model.IecLink{})
	}
	businessTypeStore := model.NewBusinessTypeStore(relationDB)
	devicePointMappingStore := model.NewDevicePointMappingStore(relationDB)
	iecLinkStore := model.NewIecLinkStore(relationDB)
	iecDeviceStore := model.NewIecDeviceStore(relationDB)
	importTaskStore := model.NewIecImportTaskStore(relationDB)
	exportTaskStore := model.NewIecExportTaskStore(relationDB)
	var cacheClearer importer.PointMappingCacheClearer
	var iecCallerClient ieccaller.IecCallerClient
	if c.IecCallerConf != nil {
		conn := zrpc.MustNewClient(*c.IecCallerConf,
			zrpc.WithUnaryClientInterceptor(grpcx.UnaryMetadataInterceptor)).Conn()
		iecCallerClient = ieccaller.NewIecCallerClient(conn)
		cacheClearer = &iecCallerCacheClearer{client: iecCallerClient}
	}
	importManager, err := importer.NewManager(c.Import, c.EffectiveRootPath(), importTaskStore, iecDeviceStore, devicePointMappingStore, cacheClearer)
	logx.Must(err)
	exportManager, err := exporter.NewManager(c.Export, c.EffectiveRootPath(), exportTaskStore, iecDeviceStore, devicePointMappingStore)
	logx.Must(err)
	// 与 mqttx 一致注册停服 wrap-up 回调：进程收到退出信号时先取消并收尾运行中的导入/导出任务。
	proc.AddWrapUpListener(func() {
		importManager.Stop()
		exportManager.Stop()
	})
	uid, err := tool.SimpleUUID()
	logx.Must(err)
	instanceID := "iecscope-" + uid
	mqttCfg := c.MqttConfig
	mqttCfg.ClientID = instanceID
	mqttCfg.Qos = 1
	mqttClient := mqttx.MustNewClient(mqttCfg)
	broadcaster := broadcast.NewBroadcaster(mqttClient, instanceID,
		broadcast.WithPrefix(broadcast.Prefix("iecscope")))
	iecmqtt.NewBroadcast(importManager, exportManager).RegisterExecutors(broadcaster)
	if err := broadcaster.AddBroadcastHandler(); err != nil {
		logx.Must(err)
	}
	return &ServiceContext{
		Config:                  c,
		DB:                      db,
		RelationDB:              relationDB,
		BusinessTypeStore:       businessTypeStore,
		DevicePointMappingStore: devicePointMappingStore,
		PointTagSyncer:          tagsync.NewSyncer(devicePointMappingStore, db),
		IecCallerClient:         iecCallerClient,
		IecLinkStore:            iecLinkStore,
		IecDeviceStore:          iecDeviceStore,
		ImportTaskStore:         importTaskStore,
		ImportManager:           importManager,
		ExportTaskStore:         exportTaskStore,
		ExportManager:           exportManager,
		MqttClient:              mqttClient,
		Broadcaster:             broadcaster,
		BroadcastInstanceID:     instanceID,
	}
}

// Close 释放查询连接，供进程退出时统一回收。
func (s *ServiceContext) Close() {
	if s.ImportManager != nil {
		s.ImportManager.Stop()
	}
	if s.ExportManager != nil {
		s.ExportManager.Stop()
	}
	if s.MqttClient != nil {
		s.MqttClient.Close()
	}
	if s.DB != nil {
		_ = s.DB.Close()
	}
	if s.RelationDB != nil && s.RelationDB.DB != nil {
		if sqlDB, err := s.RelationDB.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}

package dispatch

import "zero-service/app/iecscope/iecscope"

// IECScope 网关方法。
const (
	MethodIecScopeListStations                    = "iecscope.listStations"
	MethodIecScopeGetDashboardOverview            = "iecscope.getDashboardOverview"
	MethodIecScopeListLinks                       = "iecscope.listLinks"
	MethodIecScopeGetStationDetail                = "iecscope.getStationDetail"
	MethodIecScopeGetLinkDetail                   = "iecscope.getLinkDetail"
	MethodIecScopeListPoints                      = "iecscope.listPoints"
	MethodIecScopeListPointsByCursor              = "iecscope.listPointsByCursor"
	MethodIecScopeCreatePointMapping              = "iecscope.createPointMapping"
	MethodIecScopeUpdatePointMapping              = "iecscope.updatePointMapping"
	MethodIecScopeBindDevicePoints                = "iecscope.bindDevicePoints"
	MethodIecScopeUnbindDevicePoints              = "iecscope.unbindDevicePoints"
	MethodIecScopeBindBusinessTypePoints          = "iecscope.bindBusinessTypePoints"
	MethodIecScopeUnbindBusinessTypePoints        = "iecscope.unbindBusinessTypePoints"
	MethodIecScopeQueryLatest                     = "iecscope.queryLatest"
	MethodIecScopeQuerySeries                     = "iecscope.querySeries"
	MethodIecScopeQueryRecords                    = "iecscope.queryRecords"
	MethodIecScopeQueryChanges                    = "iecscope.queryChanges"
	MethodIecScopeQuerySinglePointAlarmEvents     = "iecscope.querySinglePointAlarmEvents"
	MethodIecScopeQuerySinglePointAlarmCountStats = "iecscope.querySinglePointAlarmCountStats"
	MethodIecScopeQueryTypeStats                  = "iecscope.queryTypeStats"
	MethodIecScopeQueryPointStats                 = "iecscope.queryPointStats"
	MethodIecScopeQueryConsumption                = "iecscope.queryConsumption"
	MethodIecScopeQueryPointConsumption           = "iecscope.queryPointConsumption"
	MethodIecScopeQueryAnalogStats                = "iecscope.queryAnalogStats"
	MethodIecScopeQueryPointAnalogStats           = "iecscope.queryPointAnalogStats"
	MethodIecScopeQueryCountStats                 = "iecscope.queryCountStats"
	MethodIecScopeQueryRaw                        = "iecscope.queryRaw"
	MethodIecScopeGetDataDictionary               = "iecscope.getDataDictionary"
	MethodIecScopeListBusinessTypes               = "iecscope.listBusinessTypes"
	MethodIecScopeListDevices                     = "iecscope.listDevices"
	MethodIecScopeListDevicesByCursor             = "iecscope.listDevicesByCursor"
	MethodIecScopeCreateImportTask                = "iecscope.createImportTask"
	MethodIecScopeListImportTasks                 = "iecscope.listImportTasks"
	MethodIecScopeStopImportTask                  = "iecscope.stopImportTask"
	MethodIecScopeCreateExportTask                = "iecscope.createExportTask"
	MethodIecScopeListExportTasks                 = "iecscope.listExportTasks"
	MethodIecScopeStopExportTask                  = "iecscope.stopExportTask"
	MethodIecScopeListTables                      = "iecscope.listTables"
	MethodIecScopeDescribeTable                   = "iecscope.describeTable"
	MethodIecScopeGetStorageStats                 = "iecscope.getStorageStats"
	MethodIecScopeListStableStats                 = "iecscope.listStableStats"
	MethodIecScopeGetStableDataMetrics            = "iecscope.getStableDataMetrics"
	MethodIecScopeGetClusterStats                 = "iecscope.getClusterStats"
	MethodIecScopeGetWriteStats                   = "iecscope.getWriteStats"
	MethodIecScopeGetQueryStats                   = "iecscope.getQueryStats"
	MethodIecScopeListRunningQueries              = "iecscope.listRunningQueries"
	MethodIecScopeListStorageApps                 = "iecscope.listStorageApps"
	MethodIecScopeDeletePointSubtable             = "iecscope.deletePointSubtable"
	MethodIecScopeClearPointSubtable              = "iecscope.clearPointSubtable"
	MethodIecScopeClearStableData                 = "iecscope.clearStableData"
	MethodIecScopeListTsmas                       = "iecscope.listTsmas"
	MethodIecScopeDropTsma                        = "iecscope.dropTsma"
	MethodIecScopeListStreams                     = "iecscope.listStreams"
	MethodIecScopeStopStream                      = "iecscope.stopStream"
	MethodIecScopeStartStream                     = "iecscope.startStream"
	MethodIecScopeDropStream                      = "iecscope.dropStream"
	MethodIecScopeDescribePointSubtable           = "iecscope.describePointSubtable"
	MethodIecScopeListPointSubtables              = "iecscope.listPointSubtables"
)

func iecscopeRoutes(client iecscope.IecScopeClient) map[string]Handler {
	return map[string]Handler{
		MethodIecScopeListStations:                    relay(client.ListStations),
		MethodIecScopeGetDashboardOverview:            relay(client.GetDashboardOverview),
		MethodIecScopeListLinks:                       relay(client.ListLinks),
		MethodIecScopeGetStationDetail:                relay(client.GetStationDetail),
		MethodIecScopeGetLinkDetail:                   relay(client.GetLinkDetail),
		MethodIecScopeListPoints:                      relay(client.ListPoints),
		MethodIecScopeListPointsByCursor:              relay(client.ListPointsByCursor),
		MethodIecScopeCreatePointMapping:              relay(client.CreatePointMapping),
		MethodIecScopeUpdatePointMapping:              relay(client.UpdatePointMapping),
		MethodIecScopeBindDevicePoints:                relay(client.BindDevicePoints),
		MethodIecScopeUnbindDevicePoints:              relay(client.UnbindDevicePoints),
		MethodIecScopeBindBusinessTypePoints:          relay(client.BindBusinessTypePoints),
		MethodIecScopeUnbindBusinessTypePoints:        relay(client.UnbindBusinessTypePoints),
		MethodIecScopeQueryLatest:                     relay(client.QueryLatest),
		MethodIecScopeQuerySeries:                     relay(client.QuerySeries),
		MethodIecScopeQueryRecords:                    relay(client.QueryRecords),
		MethodIecScopeQueryChanges:                    relay(client.QueryChanges),
		MethodIecScopeQuerySinglePointAlarmEvents:     relay(client.QuerySinglePointAlarmEvents),
		MethodIecScopeQuerySinglePointAlarmCountStats: relay(client.QuerySinglePointAlarmCountStats),
		MethodIecScopeQueryTypeStats:                  relay(client.QueryTypeStats),
		MethodIecScopeQueryPointStats:                 relay(client.QueryPointStats),
		MethodIecScopeQueryConsumption:                relay(client.QueryConsumption),
		MethodIecScopeQueryPointConsumption:           relay(client.QueryPointConsumption),
		MethodIecScopeQueryAnalogStats:                relay(client.QueryAnalogStats),
		MethodIecScopeQueryPointAnalogStats:           relay(client.QueryPointAnalogStats),
		MethodIecScopeQueryCountStats:                 relay(client.QueryCountStats),
		MethodIecScopeQueryRaw:                        relay(client.QueryRaw),
		MethodIecScopeGetDataDictionary:               relay(client.GetDataDictionary),
		MethodIecScopeListBusinessTypes:               relay(client.ListBusinessTypes),
		MethodIecScopeListDevices:                     relay(client.ListDevices),
		MethodIecScopeListDevicesByCursor:             relay(client.ListDevicesByCursor),
		MethodIecScopeCreateImportTask:                relay(client.CreateImportTask),
		MethodIecScopeListImportTasks:                 relay(client.ListImportTasks),
		MethodIecScopeStopImportTask:                  relay(client.StopImportTask),
		MethodIecScopeCreateExportTask:                relay(client.CreateExportTask),
		MethodIecScopeListExportTasks:                 relay(client.ListExportTasks),
		MethodIecScopeStopExportTask:                  relay(client.StopExportTask),
		MethodIecScopeListTables:                      relay(client.ListTables),
		MethodIecScopeDescribeTable:                   relay(client.DescribeTable),
		MethodIecScopeGetStorageStats:                 relay(client.GetStorageStats),
		MethodIecScopeListStableStats:                 relay(client.ListStableStats),
		MethodIecScopeGetStableDataMetrics:            relay(client.GetStableDataMetrics),
		MethodIecScopeGetClusterStats:                 relay(client.GetClusterStats),
		MethodIecScopeGetWriteStats:                   relay(client.GetWriteStats),
		MethodIecScopeGetQueryStats:                   relay(client.GetQueryStats),
		MethodIecScopeListRunningQueries:              relay(client.ListRunningQueries),
		MethodIecScopeListStorageApps:                 relay(client.ListStorageApps),
		MethodIecScopeDeletePointSubtable:             relay(client.DeletePointSubtable),
		MethodIecScopeClearPointSubtable:              relay(client.ClearPointSubtable),
		MethodIecScopeClearStableData:                 relay(client.ClearStableData),
		MethodIecScopeListTsmas:                       relay(client.ListTsmas),
		MethodIecScopeDropTsma:                        relay(client.DropTsma),
		MethodIecScopeListStreams:                     relay(client.ListStreams),
		MethodIecScopeStopStream:                      relay(client.StopStream),
		MethodIecScopeStartStream:                     relay(client.StartStream),
		MethodIecScopeDropStream:                      relay(client.DropStream),
		MethodIecScopeDescribePointSubtable:           relay(client.DescribePointSubtable),
		MethodIecScopeListPointSubtables:              relay(client.ListPointSubtables),
	}
}

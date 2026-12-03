package dispatch

import "zero-service/app/iecscope/iecscope"

// IECScope 网关方法。
const (
	MethodIecScopeListStations      = "iecscope.listStations"
	MethodIecScopeListLinks         = "iecscope.listLinks"
	MethodIecScopeListPoints        = "iecscope.listPoints"
	MethodIecScopeQueryLatest       = "iecscope.queryLatest"
	MethodIecScopeQuerySeries       = "iecscope.querySeries"
	MethodIecScopeQueryRecords      = "iecscope.queryRecords"
	MethodIecScopeQueryTypeStats    = "iecscope.queryTypeStats"
	MethodIecScopeQueryPointStats   = "iecscope.queryPointStats"
	MethodIecScopeQueryConsumption  = "iecscope.queryConsumption"
	MethodIecScopeQueryAnalogStats  = "iecscope.queryAnalogStats"
	MethodIecScopeQueryRaw          = "iecscope.queryRaw"
	MethodIecScopeGetDataDictionary = "iecscope.getDataDictionary"
	MethodIecScopeListTables        = "iecscope.listTables"
)

func iecscopeRoutes(client iecscope.IecScopeClient) map[string]Handler {
	return map[string]Handler{
		MethodIecScopeListStations:      relay(client.ListStations),
		MethodIecScopeListLinks:         relay(client.ListLinks),
		MethodIecScopeListPoints:        relay(client.ListPoints),
		MethodIecScopeQueryLatest:       relay(client.QueryLatest),
		MethodIecScopeQuerySeries:       relay(client.QuerySeries),
		MethodIecScopeQueryRecords:      relay(client.QueryRecords),
		MethodIecScopeQueryTypeStats:    relay(client.QueryTypeStats),
		MethodIecScopeQueryPointStats:   relay(client.QueryPointStats),
		MethodIecScopeQueryConsumption:  relay(client.QueryConsumption),
		MethodIecScopeQueryAnalogStats:  relay(client.QueryAnalogStats),
		MethodIecScopeQueryRaw:          relay(client.QueryRaw),
		MethodIecScopeGetDataDictionary: relay(client.GetDataDictionary),
		MethodIecScopeListTables:        relay(client.ListTables),
	}
}

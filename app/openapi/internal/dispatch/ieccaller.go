package dispatch

import "zero-service/app/ieccaller/ieccaller"

// IecCaller 方法常量。
const (
	MethodIecCallerPing = "ieccaller.ping"

	// IEC 104 控制指令
	MethodIecCallerSendTestCmd                 = "ieccaller.sendTestCmd"
	MethodIecCallerSendReadCmd                 = "ieccaller.sendReadCmd"
	MethodIecCallerSendInterrogationCmd        = "ieccaller.sendInterrogationCmd"
	MethodIecCallerSendCounterInterrogationCmd = "ieccaller.sendCounterInterrogationCmd"
	MethodIecCallerSendCommand                 = "ieccaller.sendCommand"
	MethodIecCallerSendSingleCommand           = "ieccaller.sendSingleCommand"
	MethodIecCallerSendDoubleCommand           = "ieccaller.sendDoubleCommand"
	MethodIecCallerSendStepCommand             = "ieccaller.sendStepCommand"
	MethodIecCallerSendSetpointNormalized      = "ieccaller.sendSetpointNormalized"
	MethodIecCallerSendSetpointScaled          = "ieccaller.sendSetpointScaled"
	MethodIecCallerSendSetpointFloat           = "ieccaller.sendSetpointFloat"
	MethodIecCallerSendBitstringCommand        = "ieccaller.sendBitstringCommand"

	// 点位映射维护
	MethodIecCallerCreatePointMapping     = "ieccaller.createPointMapping"
	MethodIecCallerUpdatePointMapping     = "ieccaller.updatePointMapping"
	MethodIecCallerDeletePointMapping     = "ieccaller.deletePointMapping"
	MethodIecCallerQueryPointMappingById  = "ieccaller.queryPointMappingById"
	MethodIecCallerQueryPointMappingByKey = "ieccaller.queryPointMappingByKey"
	MethodIecCallerPageListPointMapping   = "ieccaller.pageListPointMapping"
	MethodIecCallerClearPointMappingCache = "ieccaller.clearPointMappingCache"

	// 设备通道维护
	MethodIecCallerBindDevicePoints         = "ieccaller.bindDevicePoints"
	MethodIecCallerUnbindDevicePoints       = "ieccaller.unbindDevicePoints"
	MethodIecCallerBindBusinessTypePoints   = "ieccaller.bindBusinessTypePoints"
	MethodIecCallerUnbindBusinessTypePoints = "ieccaller.unbindBusinessTypePoints"

	// 设备维护
	MethodIecCallerCreateDevice    = "ieccaller.createDevice"
	MethodIecCallerUpdateDevice    = "ieccaller.updateDevice"
	MethodIecCallerDeleteDevice    = "ieccaller.deleteDevice"
	MethodIecCallerQueryDeviceById = "ieccaller.queryDeviceById"
	MethodIecCallerListDevices     = "ieccaller.listDevices"

	// 字典查询
	MethodIecCallerListTypeCh               = "ieccaller.listTypeCh"
	MethodIecCallerListPointTypeCh          = "ieccaller.listPointTypeCh"
	MethodIecCallerListCotCh                = "ieccaller.listCotCh"
	MethodIecCallerListBusinessTypes        = "ieccaller.listBusinessTypes"
	MethodIecCallerCreateBusinessType       = "ieccaller.createBusinessType"
	MethodIecCallerUpdateBusinessTypeStatus = "ieccaller.updateBusinessTypeStatus"
)

func ieccallerRoutes(client ieccaller.IecCallerClient) map[string]Handler {
	return map[string]Handler{
		MethodIecCallerPing: relay(client.Ping),

		// IEC 104 控制指令
		MethodIecCallerSendTestCmd:                 relay(client.SendTestCmd),
		MethodIecCallerSendReadCmd:                 relay(client.SendReadCmd),
		MethodIecCallerSendInterrogationCmd:        relay(client.SendInterrogationCmd),
		MethodIecCallerSendCounterInterrogationCmd: relay(client.SendCounterInterrogationCmd),
		MethodIecCallerSendCommand:                 relay(client.SendCommand),
		MethodIecCallerSendSingleCommand:           relay(client.SendSingleCommand),
		MethodIecCallerSendDoubleCommand:           relay(client.SendDoubleCommand),
		MethodIecCallerSendStepCommand:             relay(client.SendStepCommand),
		MethodIecCallerSendSetpointNormalized:      relay(client.SendSetpointNormalized),
		MethodIecCallerSendSetpointScaled:          relay(client.SendSetpointScaled),
		MethodIecCallerSendSetpointFloat:           relay(client.SendSetpointFloat),
		MethodIecCallerSendBitstringCommand:        relay(client.SendBitstringCommand),

		// 点位映射维护
		MethodIecCallerCreatePointMapping:     relay(client.CreatePointMapping),
		MethodIecCallerUpdatePointMapping:     relay(client.UpdatePointMapping),
		MethodIecCallerDeletePointMapping:     relay(client.DeletePointMapping),
		MethodIecCallerQueryPointMappingById:  relay(client.QueryPointMappingById),
		MethodIecCallerQueryPointMappingByKey: relay(client.QueryPointMappingByKey),
		MethodIecCallerPageListPointMapping:   relay(client.PageListPointMapping),
		MethodIecCallerClearPointMappingCache: relay(client.ClearPointMappingCache),

		// 点位批量绑定/解绑
		MethodIecCallerBindDevicePoints:         relay(client.BindDevicePoints),
		MethodIecCallerUnbindDevicePoints:       relay(client.UnbindDevicePoints),
		MethodIecCallerBindBusinessTypePoints:   relay(client.BindBusinessTypePoints),
		MethodIecCallerUnbindBusinessTypePoints: relay(client.UnbindBusinessTypePoints),

		// 设备维护
		MethodIecCallerCreateDevice:    relay(client.CreateDevice),
		MethodIecCallerUpdateDevice:    relay(client.UpdateDevice),
		MethodIecCallerDeleteDevice:    relay(client.DeleteDevice),
		MethodIecCallerQueryDeviceById: relay(client.QueryDeviceById),
		MethodIecCallerListDevices:     relay(client.ListDevices),

		// 字典查询
		MethodIecCallerListTypeCh:               relay(client.ListTypeCh),
		MethodIecCallerListPointTypeCh:          relay(client.ListPointTypeCh),
		MethodIecCallerListCotCh:                relay(client.ListCotCh),
		MethodIecCallerListBusinessTypes:        relay(client.ListBusinessTypes),
		MethodIecCallerCreateBusinessType:       relay(client.CreateBusinessType),
		MethodIecCallerUpdateBusinessTypeStatus: relay(client.UpdateBusinessTypeStatus),
	}
}

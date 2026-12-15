package util

import "github.com/wendy512/go-iecp5/asdu"

// 成组启动事件保留位（BS2[7..8]）。标准位使用 go-iecp5 的 asdu.StartEvent 枚举。
const (
	SEPReserve1 asdu.StartEvent = 1 << 6
	SEPReserve2 asdu.StartEvent = 1 << 7
)

// 输出电路信息保留位（BS4[5..8]）。标准位使用 go-iecp5 的 asdu.OutputCircuitInfo 枚举。
const (
	OCIReserve1 asdu.OutputCircuitInfo = 1 << 4
	OCIReserve2 asdu.OutputCircuitInfo = 1 << 5
	OCIReserve3 asdu.OutputCircuitInfo = 1 << 6
	OCIReserve4 asdu.OutputCircuitInfo = 1 << 7
)

// StartEventHas 判断成组启动事件位串是否包含指定枚举位。
func StartEventHas(event, flag asdu.StartEvent) bool {
	return event&flag != 0
}

// OutputCircuitHas 判断输出电路信息位串是否包含指定枚举位。
func OutputCircuitHas(oci, flag asdu.OutputCircuitInfo) bool {
	return oci&flag != 0
}

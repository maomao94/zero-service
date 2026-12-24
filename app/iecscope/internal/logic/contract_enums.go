package logic

import "zero-service/model"

// 以下常量与 proto 普通标量字段的原始取值一一对应，避免 protojson 枚举名与数值混用。

type PointType = int32

const (
	PointType_POINT_TYPE_UNSPECIFIED           PointType = 0
	PointType_POINT_TYPE_SINGLE_POINT          PointType = 1
	PointType_POINT_TYPE_DOUBLE_POINT          PointType = 2
	PointType_POINT_TYPE_MEASURED_SCALED       PointType = 3
	PointType_POINT_TYPE_MEASURED_NORMAL       PointType = 4
	PointType_POINT_TYPE_STEP_POSITION         PointType = 5
	PointType_POINT_TYPE_BIT_STRING32          PointType = 6
	PointType_POINT_TYPE_MEASURED_FLOAT        PointType = 7
	PointType_POINT_TYPE_COUNTER               PointType = 8
	PointType_POINT_TYPE_PROTECTION_EVENT      PointType = 9
	PointType_POINT_TYPE_PACKED_START_EVENT    PointType = 10
	PointType_POINT_TYPE_PACKED_OUTPUT_CIRCUIT PointType = 11
	PointType_POINT_TYPE_PACKED_SINGLE_POINT   PointType = 12
	PointType_POINT_TYPE_UNKNOWN               PointType = 21
)

var PointType_name = map[int32]string{
	PointType_POINT_TYPE_UNSPECIFIED:           "POINT_TYPE_UNSPECIFIED",
	PointType_POINT_TYPE_SINGLE_POINT:          "POINT_TYPE_SINGLE_POINT",
	PointType_POINT_TYPE_DOUBLE_POINT:          "POINT_TYPE_DOUBLE_POINT",
	PointType_POINT_TYPE_MEASURED_SCALED:       "POINT_TYPE_MEASURED_SCALED",
	PointType_POINT_TYPE_MEASURED_NORMAL:       "POINT_TYPE_MEASURED_NORMAL",
	PointType_POINT_TYPE_STEP_POSITION:         "POINT_TYPE_STEP_POSITION",
	PointType_POINT_TYPE_BIT_STRING32:          "POINT_TYPE_BIT_STRING32",
	PointType_POINT_TYPE_MEASURED_FLOAT:        "POINT_TYPE_MEASURED_FLOAT",
	PointType_POINT_TYPE_COUNTER:               "POINT_TYPE_COUNTER",
	PointType_POINT_TYPE_PROTECTION_EVENT:      "POINT_TYPE_PROTECTION_EVENT",
	PointType_POINT_TYPE_PACKED_START_EVENT:    "POINT_TYPE_PACKED_START_EVENT",
	PointType_POINT_TYPE_PACKED_OUTPUT_CIRCUIT: "POINT_TYPE_PACKED_OUTPUT_CIRCUIT",
	PointType_POINT_TYPE_PACKED_SINGLE_POINT:   "POINT_TYPE_PACKED_SINGLE_POINT",
	PointType_POINT_TYPE_UNKNOWN:               "POINT_TYPE_UNKNOWN",
}

type PointValueType = int32

const (
	PointValueType_POINT_VALUE_TYPE_UNSPECIFIED PointValueType = 0
	PointValueType_POINT_VALUE_TYPE_BOOL        PointValueType = 1
	PointValueType_POINT_VALUE_TYPE_INT         PointValueType = 2
	PointValueType_POINT_VALUE_TYPE_FLOAT       PointValueType = 3
)

type AggregateFunc = int32

const (
	AggregateFunc_AGG_FUNC_UNSPECIFIED AggregateFunc = 0
	AggregateFunc_AGG_FUNC_AVG         AggregateFunc = 1
	AggregateFunc_AGG_FUNC_MAX         AggregateFunc = 2
	AggregateFunc_AGG_FUNC_MIN         AggregateFunc = 3
	AggregateFunc_AGG_FUNC_FIRST       AggregateFunc = 4
	AggregateFunc_AGG_FUNC_LAST        AggregateFunc = 5
	AggregateFunc_AGG_FUNC_SUM         AggregateFunc = 6
	AggregateFunc_AGG_FUNC_COUNT       AggregateFunc = 7
)

type PointStatsOrder = int32

const (
	PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED     PointStatsOrder = 0
	PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC PointStatsOrder = 1
	PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC     PointStatsOrder = 2
	PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC    PointStatsOrder = 3
)

type EnergyGroup = int32

const (
	EnergyGroup_ENERGY_GROUP_UNSPECIFIED EnergyGroup = 0
	EnergyGroup_ENERGY_GROUP_NONE        EnergyGroup = 1
	EnergyGroup_ENERGY_GROUP_STATION     EnergyGroup = 2
	EnergyGroup_ENERGY_GROUP_LINK        EnergyGroup = 3
	EnergyGroup_ENERGY_GROUP_POINT       EnergyGroup = 4
	EnergyGroup_ENERGY_GROUP_DEVICE      EnergyGroup = 5
)

type TimeGranularity = int32

const (
	TimeGranularity_TIME_GRANULARITY_UNSPECIFIED TimeGranularity = 0
	TimeGranularity_TIME_GRANULARITY_HOUR        TimeGranularity = 1
	TimeGranularity_TIME_GRANULARITY_DAY         TimeGranularity = 2
	TimeGranularity_TIME_GRANULARITY_MONTH       TimeGranularity = 3
	TimeGranularity_TIME_GRANULARITY_YEAR        TimeGranularity = 4
)

type RawColumnType = int32

const (
	RawColumnType_RAW_COLUMN_TYPE_UNSPECIFIED RawColumnType = 0
	RawColumnType_RAW_COLUMN_TYPE_BOOL        RawColumnType = 1
	RawColumnType_RAW_COLUMN_TYPE_TINYINT     RawColumnType = 2
	RawColumnType_RAW_COLUMN_TYPE_SMALLINT    RawColumnType = 3
	RawColumnType_RAW_COLUMN_TYPE_INT         RawColumnType = 4
	RawColumnType_RAW_COLUMN_TYPE_BIGINT      RawColumnType = 5
	RawColumnType_RAW_COLUMN_TYPE_UTINYINT    RawColumnType = 6
	RawColumnType_RAW_COLUMN_TYPE_USMALLINT   RawColumnType = 7
	RawColumnType_RAW_COLUMN_TYPE_UINT        RawColumnType = 8
	RawColumnType_RAW_COLUMN_TYPE_UBIGINT     RawColumnType = 9
	RawColumnType_RAW_COLUMN_TYPE_FLOAT       RawColumnType = 10
	RawColumnType_RAW_COLUMN_TYPE_DOUBLE      RawColumnType = 11
	RawColumnType_RAW_COLUMN_TYPE_BINARY      RawColumnType = 12
	RawColumnType_RAW_COLUMN_TYPE_VARBINARY   RawColumnType = 13
	RawColumnType_RAW_COLUMN_TYPE_VARCHAR     RawColumnType = 14
	RawColumnType_RAW_COLUMN_TYPE_NCHAR       RawColumnType = 15
	RawColumnType_RAW_COLUMN_TYPE_JSON        RawColumnType = 16
	RawColumnType_RAW_COLUMN_TYPE_TIMESTAMP   RawColumnType = 17
	RawColumnType_RAW_COLUMN_TYPE_GEOMETRY    RawColumnType = 18
	RawColumnType_RAW_COLUMN_TYPE_DECIMAL     RawColumnType = 19
)

type DataMetricsStatus = int32

const (
	DataMetricsStatus_DATA_METRICS_STATUS_UNSPECIFIED DataMetricsStatus = 0
	DataMetricsStatus_DATA_METRICS_STATUS_SKIPPED     DataMetricsStatus = 1
	DataMetricsStatus_DATA_METRICS_STATUS_OK          DataMetricsStatus = 2
	DataMetricsStatus_DATA_METRICS_STATUS_TIMEOUT     DataMetricsStatus = 3
	DataMetricsStatus_DATA_METRICS_STATUS_ERROR       DataMetricsStatus = 4
)

type LedgerType = string

const (
	LedgerType_LEDGER_TYPE_UNSPECIFIED LedgerType = ""
	LedgerType_LEDGER_TYPE_DEVICE      LedgerType = model.ImportLedgerTypeDevice
	LedgerType_LEDGER_TYPE_POINT       LedgerType = model.ImportLedgerTypePoint
)

type LedgerExportFormat = string

const (
	LedgerExportFormat_LEDGER_EXPORT_FORMAT_UNSPECIFIED LedgerExportFormat = ""
	LedgerExportFormat_LEDGER_EXPORT_FORMAT_XLSX        LedgerExportFormat = model.ExportFormatXLSX
	LedgerExportFormat_LEDGER_EXPORT_FORMAT_CSV         LedgerExportFormat = model.ExportFormatCSV
)

package logic

import (
	"zero-service/app/iecscope/iecscope"
	"zero-service/common/errx"
	"zero-service/common/iec104/asdutype"
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"
)

// validateSelector 校验点位定位：pointId 优先；未提供时 host/port 必填，pointType 必填。
func validateSelector(point *iecscope.PointSelector) error {
	if point == nil {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "point 不能为空")
	}
	if point.GetPointType() == iecscope.PointType_POINT_TYPE_UNSPECIFIED {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "point.pointType 不能为空")
	}
	if point.GetPointId() != "" {
		if !util.ValidPointID(point.GetPointId()) {
			return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "point.pointId 格式不合法")
		}
	} else if point.GetLinkId() != "" {
		if !util.ValidLinkID(point.GetLinkId()) {
			return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "point.linkId 格式不合法")
		}
	} else {
		if point.GetHost() == "" {
			return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "point.host 不能为空")
		}
		if !util.ValidHost(point.GetHost()) {
			return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "point.host 格式不合法")
		}
		if point.GetPort() <= 0 || point.GetPort() > 65535 {
			return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "point.port 必须在 1~65535 之间")
		}
	}
	if point.GetCoa() < 0 || point.GetIoa() < 0 {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "point.coa 与 point.ioa 不能为负数")
	}
	if point.GetStation() != "" && len(point.GetStation()) > 64 {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "point.station 过长")
	}
	return nil
}

// validateSelectors 校验批量点位，数量不能为 0 且不能超过上限。
func validateSelectors(points []*iecscope.PointSelector, max int) error {
	if len(points) == 0 {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, "points 不能为空")
	}
	if len(points) > max {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "points 最多 %d 个", max)
	}
	for _, point := range points {
		if err := validateSelector(point); err != nil {
			return err
		}
	}
	return nil
}

// validateTimeRange 校验时间区间，两端都为 0 表示不限制；同时给出时按 start<=end。
func validateTimeRange(start, end int64) error {
	if start < 0 || end < 0 {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "时间不能为负数")
	}
	if start > 0 && end > 0 && start > end {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, "startTime 不能晚于 endTime")
	}
	return nil
}

// dataTypeOf 把契约枚举映射为协议业务分类。
func dataTypeOf(pointType iecscope.PointType) (asdutype.DataType, bool) {
	switch pointType {
	case iecscope.PointType_POINT_TYPE_SINGLE_POINT:
		return asdutype.SinglePoint, true
	case iecscope.PointType_POINT_TYPE_DOUBLE_POINT:
		return asdutype.DoublePoint, true
	case iecscope.PointType_POINT_TYPE_MEASURED_SCALED:
		return asdutype.MeasuredValueScaled, true
	case iecscope.PointType_POINT_TYPE_MEASURED_NORMAL:
		return asdutype.MeasuredValueNormal, true
	case iecscope.PointType_POINT_TYPE_STEP_POSITION:
		return asdutype.StepPosition, true
	case iecscope.PointType_POINT_TYPE_BIT_STRING32:
		return asdutype.BitString32, true
	case iecscope.PointType_POINT_TYPE_MEASURED_FLOAT:
		return asdutype.MeasuredValueFloat, true
	case iecscope.PointType_POINT_TYPE_COUNTER:
		return asdutype.IntegratedTotals, true
	case iecscope.PointType_POINT_TYPE_PROTECTION_EVENT:
		return asdutype.EventOfProtectionEquipment, true
	case iecscope.PointType_POINT_TYPE_PACKED_START_EVENT:
		return asdutype.PackedStartEventsOfProtectionEquipment, true
	case iecscope.PointType_POINT_TYPE_PACKED_OUTPUT_CIRCUIT:
		return asdutype.PackedOutputCircuitInfo, true
	case iecscope.PointType_POINT_TYPE_PACKED_SINGLE_POINT:
		return asdutype.PackedSinglePointWithSCD, true
	case iecscope.PointType_POINT_TYPE_UNKNOWN:
		return asdutype.UNKNOWN, true
	default:
		return asdutype.UNKNOWN, false
	}
}

// valueTypeOf 返回点位主值的协议类型。
func valueTypeOf(pointType iecscope.PointType) iecscope.PointValueType {
	switch pointType {
	case iecscope.PointType_POINT_TYPE_SINGLE_POINT:
		return iecscope.PointValueType_POINT_VALUE_TYPE_BOOL
	case iecscope.PointType_POINT_TYPE_MEASURED_FLOAT:
		return iecscope.PointValueType_POINT_VALUE_TYPE_FLOAT
	case iecscope.PointType_POINT_TYPE_UNSPECIFIED:
		return iecscope.PointValueType_POINT_VALUE_TYPE_UNSPECIFIED
	default:
		return iecscope.PointValueType_POINT_VALUE_TYPE_INT
	}
}

// resolveQuery 返回点位超表名、主值列与标签过滤条件。
// 查询走超表 + 标签过滤，点位没有数据时返回空结果，而不是子表不存在的错误。
func resolveQuery(point *iecscope.PointSelector) (table, valueColumn string, filters []tsdbx.Filter, err error) {
	dataType, ok := dataTypeOf(point.GetPointType())
	if !ok {
		return "", "", nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "point.pointType 不合法")
	}
	table, valueColumn, ok = rawpoint.Stable(dataType)
	if !ok {
		return "", "", nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "point.pointType 不合法")
	}
	filters = make([]tsdbx.Filter, 0, 5)
	if point.GetPointId() != "" {
		filters = append(filters, tsdbx.Filter{Column: "tag_point_id", Value: point.GetPointId()})
	} else {
		linkID := point.GetLinkId()
		if linkID == "" {
			linkID = util.LinkID(point.GetHost(), int(point.GetPort()))
		}
		filters = append(filters,
			tsdbx.Filter{Column: "tag_link_id", Value: linkID},
			tsdbx.Filter{Column: "tag_coa", Value: int64(point.GetCoa())},
			tsdbx.Filter{Column: "tag_ioa", Value: int64(point.GetIoa())},
		)
	}
	if point.GetStation() != "" {
		filters = append(filters, tsdbx.Filter{Column: "tag_station", Value: point.GetStation()})
	}
	return table, valueColumn, filters, nil
}

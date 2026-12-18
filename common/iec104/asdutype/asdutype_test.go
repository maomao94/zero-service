package asdutype

import (
	"testing"

	"github.com/wendy512/go-iecp5/asdu"
)

func TestGetDataType(t *testing.T) {
	cases := []struct {
		typeID asdu.TypeID
		want   DataType
	}{
		{asdu.M_SP_NA_1, SinglePoint},
		{asdu.M_SP_TB_1, SinglePoint},
		{asdu.M_DP_NA_1, DoublePoint},
		{asdu.M_ST_NA_1, StepPosition},
		{asdu.M_BO_NA_1, BitString32},
		{asdu.M_ME_NB_1, MeasuredValueScaled},
		{asdu.M_ME_NA_1, MeasuredValueNormal},
		{asdu.M_ME_NC_1, MeasuredValueFloat},
		{asdu.M_IT_NA_1, IntegratedTotals},
		{asdu.M_EP_TA_1, EventOfProtectionEquipment},
		{asdu.M_EP_TB_1, PackedStartEventsOfProtectionEquipment},
		{asdu.M_EP_TC_1, PackedOutputCircuitInfo},
		{asdu.M_PS_NA_1, PackedSinglePointWithSCD},
		{asdu.M_EI_NA_1, EndOfInitialization},
		{asdu.C_SE_NC_1, SetSetpointFloat},
		{asdu.C_SC_NA_1, SetSingleCommand},
		{asdu.TypeID(200), UNKNOWN},
	}
	for _, c := range cases {
		if got := GetDataType(c.typeID); got != c.want {
			t.Fatalf("GetDataType(%v) = %d, want %d", c.typeID, got, c.want)
		}
	}
}

func TestGenTypeName(t *testing.T) {
	cases := []struct {
		typeID asdu.TypeID
		want   string
	}{
		{asdu.M_SP_NA_1, "M_SP_NA_1"},
		{asdu.M_ME_NC_1, "M_ME_NC_1"},
		{asdu.C_SE_NC_1, "C_SE_NC_1"},
		{asdu.TypeID(200), "200"},
	}
	for _, c := range cases {
		if got := GenTypeName(c.typeID); got != c.want {
			t.Fatalf("GenTypeName(%v) = %q, want %q", c.typeID, got, c.want)
		}
	}
}

func TestIsMonitoring(t *testing.T) {
	if !IsMonitoring(SinglePoint) || !IsMonitoring(PackedSinglePointWithSCD) {
		t.Fatal("monitoring boundary types should be monitoring")
	}
	if IsMonitoring(DataType(0)) || IsMonitoring(SetSingleCommand) || IsMonitoring(EndOfInitialization) || IsMonitoring(UNKNOWN) {
		t.Fatal("unspecified/control/unknown types must not be monitoring")
	}
}

func TestIsMonitoringType(t *testing.T) {
	cases := []struct {
		name       string
		asduTypeID int
		pointType  int
		want       bool
	}{
		{"single point", 1, 1, true},
		{"measured float", 13, 7, true},
		{"packed single point", 20, 12, true},
		{"control direction", 50, 18, false},
		{"unknown type", 200, 21, false},
		{"type id out of range", 256, 0, false},
		{"negative type id", -1, 0, false},
		{"point type mismatch", 1, 2, false},
		{"unspecified point type", 1, 0, false},
	}
	for _, c := range cases {
		if got := IsMonitoringType(c.asduTypeID, c.pointType); got != c.want {
			t.Fatalf("%s: IsMonitoringType(%d, %d) = %v, want %v",
				c.name, c.asduTypeID, c.pointType, got, c.want)
		}
	}
}

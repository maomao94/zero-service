package logic

import (
	"testing"
	"time"

	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
)

func TestToPointRecordMeasuredFloat(t *testing.T) {
	row := tsdbx.Row{
		"ts":           time.UnixMicro(1700000000000000),
		"msg_id":       "m1",
		"trace_id":     "t1",
		"host_v":       "10.10.1.1",
		"port_v":       int64(2404),
		"asdu":         "M_ME_NC_1",
		"asdu_type_id": int64(13),
		"point_type":   int64(6),
		"tag_coa":      int64(1),
		"tag_ioa":      int64(1001),
		"body_time":    "2026-12-01 10:00:00.000000",
		"ioa_value":    float64(12.5),
		"tag_station":  "s1",
		"tag_link_id":  util.LinkID("10.10.1.1", 2404),
		"tag_point_id": util.PointID(util.LinkID("10.10.1.1", 2404), 1, 1001),
		"qds":          int64(0),
		"ov":           false,
		"bl":           false,
		"sb":           false,
		"nt":           false,
		"iv":           false,
	}

	record := toPointRecord(row)

	if record.GetTs() != 1700000000000000 {
		t.Fatalf("Ts = %d, want 1700000000000000", record.GetTs())
	}
	if record.GetHost() != "10.10.1.1" || record.GetPort() != 2404 {
		t.Fatalf("host/port = %q/%d", record.GetHost(), record.GetPort())
	}
	if record.GetStation() != "s1" || record.GetCoa() != 1 {
		t.Fatalf("station/coa = %q/%d", record.GetStation(), record.GetCoa())
	}
	body := record.GetMeasuredFloat()
	if body == nil {
		t.Fatal("MeasuredFloat body is nil")
	}
	if body.GetIoa() != 1001 {
		t.Fatalf("Ioa = %d, want 1001", body.GetIoa())
	}
	if body.GetValue() != 12.5 {
		t.Fatalf("Value = %v, want 12.5", body.GetValue())
	}
	if body.GetTime() != "2026-12-01 10:00:00.000000" {
		t.Fatalf("Time = %q", body.GetTime())
	}
}

func TestToPointRecordSinglePoint(t *testing.T) {
	row := tsdbx.Row{
		"ts":         time.UnixMicro(1),
		"point_type": int64(0),
		"tag_coa":    int64(1),
		"tag_ioa":    int64(7),
		"ioa_value":  true,
		"qds":        int64(3),
		"ov":         true,
	}

	body := toPointRecord(row).GetSinglePoint()
	if body == nil {
		t.Fatal("SinglePoint body is nil")
	}
	if !body.GetValue() {
		t.Fatal("Value = false, want true")
	}
	if body.GetQds() != 3 || !body.GetOv() {
		t.Fatalf("qds/ov = %d/%v", body.GetQds(), body.GetOv())
	}
}

func TestToPointRecordCounter(t *testing.T) {
	row := tsdbx.Row{
		"ts":              time.UnixMicro(1),
		"point_type":      int64(7),
		"tag_coa":         int64(1),
		"tag_ioa":         int64(9),
		"counter_reading": int64(100),
		"seq_number":      int64(2),
		"has_carry":       true,
		"is_adjusted":     false,
		"is_invalid":      false,
	}

	body := toPointRecord(row).GetCounter()
	if body == nil || body.GetValue() == nil {
		t.Fatal("Counter body is nil")
	}
	if body.GetValue().GetCounterReading() != 100 {
		t.Fatalf("CounterReading = %d, want 100", body.GetValue().GetCounterReading())
	}
	if !body.GetValue().GetHasCarry() {
		t.Fatal("HasCarry = false, want true")
	}
}

func TestPrimaryValue(t *testing.T) {
	cases := []struct {
		name   string
		value  any
		column string
		want   float64
	}{
		{"bool true", true, "ioa_value", 1},
		{"bool false", false, "ioa_value", 0},
		{"int", int64(42), "counter_reading", 42},
		{"float", float64(1.25), "ioa_value", 1.25},
		{"string", "3.5", "ioa_value", 3.5},
		{"empty column", float64(1), "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			row := tsdbx.Row{c.column: c.value}
			if got := primaryValue(row, c.column); got != c.want {
				t.Fatalf("primaryValue() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestToPointRecordIdentityFromTags(t *testing.T) {
	linkID := util.LinkID("10.10.1.1", 2404)
	pointID := util.PointID(linkID, 7, 1001)
	row := tsdbx.Row{
		"ts":           time.UnixMicro(1),
		"point_type":   int64(0),
		"tag_station":  "S1",
		"tag_link_id":  linkID,
		"tag_point_id": pointID,
		"tag_coa":      int64(7),
		"tag_ioa":      int64(1001),
		"ioa_value":    true,
	}
	record := toPointRecord(row)
	if record.GetStation() != "S1" || record.GetLinkId() != linkID || record.GetPointId() != pointID || record.GetCoa() != 7 {
		t.Fatalf("identity = %q/%q/%q/%d", record.GetStation(), record.GetLinkId(), record.GetPointId(), record.GetCoa())
	}
	if record.GetSinglePoint().GetIoa() != 1001 {
		t.Fatalf("ioa = %d, want 1001", record.GetSinglePoint().GetIoa())
	}
}

func TestClampUint32ToInt32(t *testing.T) {
	tests := []struct {
		in   uint32
		want int32
	}{
		{0, 0},
		{1, 1},
		{1 << 31, 1<<31 - 1},
		{^uint32(0), 1<<31 - 1},
	}
	for _, tt := range tests {
		if got := clampUint32ToInt32(tt.in); got != tt.want {
			t.Fatalf("clampUint32ToInt32(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

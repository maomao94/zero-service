package logic

import (
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/tsdbx"
)

func TestToPointRecordMeasuredFloat(t *testing.T) {
	point := &iecscope.PointSelector{
		Station:   "s1",
		Coa:       1,
		Ioa:       1001,
		PointType: iecscope.PointType_POINT_TYPE_MEASURED_FLOAT,
	}
	row := tsdbx.Row{
		"ts":           time.UnixMicro(1700000000000000),
		"msg_id":       "m1",
		"trace_id":     "t1",
		"host_v":       "10.10.1.1",
		"port_v":       int64(2404),
		"asdu":         "M_ME_NC_1",
		"asdu_type_id": int64(13),
		"point_type":   int64(6),
		"body_time":    "2026-12-01 10:00:00.000000",
		"ioa_value":    float64(12.5),
		"qds":          int64(0),
		"ov":           false,
		"bl":           false,
		"sb":           false,
		"nt":           false,
		"iv":           false,
	}

	record := toPointRecord(row, point)

	if record.GetTs() != 1700000000000000 {
		t.Fatalf("Ts = %d, want 1700000000000000", record.GetTs())
	}
	if record.GetHost() != "10.10.1.1" || record.GetPort() != 2404 {
		t.Fatalf("host/port = %q/%d", record.GetHost(), record.GetPort())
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
	point := &iecscope.PointSelector{
		Station:   "s1",
		Coa:       1,
		Ioa:       7,
		PointType: iecscope.PointType_POINT_TYPE_SINGLE_POINT,
	}
	row := tsdbx.Row{
		"ts":        time.UnixMicro(1),
		"ioa_value": true,
		"qds":       int64(3),
		"ov":        true,
	}

	body := toPointRecord(row, point).GetSinglePoint()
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
	point := &iecscope.PointSelector{
		Station:   "s1",
		Coa:       1,
		Ioa:       9,
		PointType: iecscope.PointType_POINT_TYPE_COUNTER,
	}
	row := tsdbx.Row{
		"ts":              time.UnixMicro(1),
		"counter_reading": int64(100),
		"seq_number":      int64(2),
		"has_carry":       true,
		"is_adjusted":     false,
		"is_invalid":      false,
	}

	body := toPointRecord(row, point).GetCounter()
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

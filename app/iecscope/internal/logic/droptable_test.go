package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

func TestBuildDropTableStatement(t *testing.T) {
	statement, err := buildDropTableStatement("iec104", "sp_h1_1_9001")
	if err != nil {
		t.Fatalf("buildDropTableStatement: %v", err)
	}
	want := "DROP TABLE IF EXISTS `iec104`.`sp_h1_1_9001`"
	if statement != want {
		t.Fatalf("statement = %q, want %q", statement, want)
	}

	for _, tc := range []struct {
		name   string
		dbName string
		table  string
	}{
		{name: "empty table", dbName: "iec104"},
		{name: "invalid db", dbName: "iec104;drop", table: "t1"},
		{name: "invalid table", dbName: "iec104", table: "t1;drop"},
		{name: "quoted table", dbName: "iec104", table: "t`1"},
	} {
		if _, err := buildDropTableStatement(tc.dbName, tc.table); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
	}
}

func TestBuildClearStableStatement(t *testing.T) {
	statement, err := buildClearStableStatement("iec104", "iec_single_point")
	if err != nil {
		t.Fatalf("buildClearStableStatement: %v", err)
	}
	want := "DELETE FROM `iec104`.`iec_single_point`"
	if statement != want {
		t.Fatalf("statement = %q, want %q", statement, want)
	}

	for _, tc := range []struct {
		name   string
		dbName string
		stable string
	}{
		{name: "empty stable", dbName: "iec104"},
		{name: "invalid db", dbName: "iec104;drop", stable: "iec_single_point"},
		{name: "invalid stable", dbName: "iec104", stable: "iec_single_point;drop"},
	} {
		if _, err := buildClearStableStatement(tc.dbName, tc.stable); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
	}
}

func TestDeletePointSubtableRejectsInvalidParams(t *testing.T) {
	ctx := context.Background()
	logic := NewDeletePointSubtableLogic(ctx, &svc.ServiceContext{})
	cases := []*iecscope.DeletePointSubtableReq{
		{},
		{Stable: "not_a_stable", PointId: "h1_1_100"},
		{Stable: "iec_single_point"},
		{Stable: "iec_single_point", PointId: "bad-point-id"},
	}
	for i, in := range cases {
		if _, err := logic.DeletePointSubtable(in); err == nil {
			t.Fatalf("case %d: expected error", i)
		}
	}
}

func TestClearStableDataRejectsInvalidParams(t *testing.T) {
	ctx := context.Background()
	logic := NewClearStableDataLogic(ctx, &svc.ServiceContext{})
	for _, stable := range []string{"", "not_a_stable", "iec_single_point;drop"} {
		if _, err := logic.ClearStableData(&iecscope.ClearStableDataReq{Stable: stable}); err == nil {
			t.Fatalf("stable %q: expected error", stable)
		}
	}
}

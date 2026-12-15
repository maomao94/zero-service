package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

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

func TestClearPointSubtableRejectsInvalidParams(t *testing.T) {
	ctx := context.Background()
	logic := NewClearPointSubtableLogic(ctx, &svc.ServiceContext{})
	cases := []*iecscope.ClearPointSubtableReq{
		{},
		{Stable: "not_a_stable", PointId: "h1_1_100"},
		{Stable: "iec_single_point"},
		{Stable: "iec_single_point", PointId: "bad-point-id"},
	}
	for i, in := range cases {
		if _, err := logic.ClearPointSubtable(in); err == nil {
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

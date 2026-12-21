package logic

import (
	"context"
	"testing"

	"zero-service/common/authctx"
	"zero-service/common/gormx"
	"zero-service/model"
)

func TestCurrentOperator(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want string
	}{
		{"no identity", context.Background(), ""},
		{"user token", authctx.WithUserID(context.Background(), "user-1"), "user-1"},
		{"open platform app", authctx.WithAppID(context.Background(), "app_1"), "app_1"},
		{
			name: "user wins over app",
			ctx:  authctx.WithAppID(authctx.WithUserID(context.Background(), "user-1"), "app_1"),
			want: "user-1",
		},
		{"blank values ignored", authctx.WithAppID(authctx.WithUserID(context.Background(), "  "), " "), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := currentOperator(tt.ctx); got != tt.want {
				t.Fatalf("currentOperator() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestToPbDevicePointMappingPreservesStringID(t *testing.T) {
	const id = "0198c0de000070008000000000000001"
	mapping := &model.IecDevicePointMapping{
		LegacyStringBaseModel: gormx.LegacyStringBaseModel{
			LegacyStringIDMixin: gormx.LegacyStringIDMixin{Id: id},
		},
		Station:   "330KV",
		LinkId:    "h1",
		Coa:       1,
		Ioa:       9001,
		PointName: model.NullableString("1号主变温度"),
		PointType: 7,
	}
	pb := toPbDevicePointMapping(mapping)
	if pb == nil {
		t.Fatal("toPbDevicePointMapping() = nil")
	}
	if pb.GetId() != id {
		t.Fatalf("pb.Id = %q, want %q", pb.GetId(), id)
	}
	if pb.GetPointName() != "1号主变温度" {
		t.Fatalf("pb.PointName = %q, want %q", pb.GetPointName(), "1号主变温度")
	}
	if pb.GetPointType() != 7 {
		t.Fatalf("pb.PointType = %d, want 7", pb.GetPointType())
	}
	if toPbDevicePointMapping(nil) != nil {
		t.Fatal("toPbDevicePointMapping(nil) != nil")
	}
}

package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

func TestDescribePointSubtableValidation(t *testing.T) {
	logic := NewDescribePointSubtableLogic(context.Background(), &svc.ServiceContext{})
	cases := []struct {
		name   string
		req    *iecscope.DescribePointSubtableReq
		expect string
	}{
		{name: "empty stable", req: &iecscope.DescribePointSubtableReq{}, expect: "stable 不能为空"},
		{name: "unknown stable", req: &iecscope.DescribePointSubtableReq{Stable: "iec_not_exists"}, expect: "未知超表"},
		{name: "empty point id", req: &iecscope.DescribePointSubtableReq{Stable: "iec_measured_value_float"}, expect: "point_id 不能为空"},
		{name: "invalid point id", req: &iecscope.DescribePointSubtableReq{Stable: "iec_measured_value_float", PointId: "bad"}, expect: "point_id 不合法"},
		{name: "missing binding hash", req: &iecscope.DescribePointSubtableReq{Stable: "iec_measured_value_float", PointId: "h1_1_9001"}, expect: "binding_hash 不能为空"},
		{name: "invalid binding hash", req: &iecscope.DescribePointSubtableReq{Stable: "iec_measured_value_float", PointId: "h1_1_9001", BindingHash: "bad"}, expect: "binding_hash 不合法"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := logic.DescribePointSubtable(tt.req)
			if err == nil || !strings.Contains(err.Error(), tt.expect) {
				t.Fatalf("err = %v, want %q", err, tt.expect)
			}
		})
	}
}

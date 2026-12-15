package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

// TestQuerySeriesRejectsUnknownPointType 校验：类型必填后，UNKNOWN 没有主值列，
// 必须在访问时序库前直接返回参数错误。
func TestQuerySeriesRejectsUnknownPointType(t *testing.T) {
	svcCtx := &svc.ServiceContext{}
	_, err := NewQuerySeriesLogic(context.Background(), svcCtx).QuerySeries(&iecscope.QuerySeriesReq{
		PointId:   "h1_1_1",
		PointType: iecscope.PointType_POINT_TYPE_UNKNOWN,
	})
	if err == nil {
		t.Fatal("pointType=UNKNOWN 应返回参数错误")
	}
}

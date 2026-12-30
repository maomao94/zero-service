package logic

import (
	"context"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

// TestQuerySinglePointAlarmEventsValidations 校验单点告警查询在访问数据库前完成参数校验。
func TestQuerySinglePointAlarmEventsValidations(t *testing.T) {
	ctx := context.Background()
	svcCtx := &svc.ServiceContext{}
	l := NewQuerySinglePointAlarmEventsLogic(ctx, svcCtx)

	if _, err := l.QuerySinglePointAlarmEvents(&iecscope.QuerySinglePointAlarmEventsReq{}); err == nil {
		t.Fatal("缺少起止时间应返回错误")
	}
	if _, err := l.QuerySinglePointAlarmEvents(&iecscope.QuerySinglePointAlarmEventsReq{
		StartTime: "2026-12-30 00:00:00",
		EndTime:   "2026-12-31 00:00:00",
		PageSize:  maxRecordsPageSize + 1,
	}); err == nil {
		t.Fatal("pageSize 超上限应返回错误")
	}
	if _, err := l.QuerySinglePointAlarmEvents(&iecscope.QuerySinglePointAlarmEventsReq{
		StartTime: "2026-12-30 00:00:00",
		EndTime:   "2026-12-31 00:00:00",
		PageToken: "invalid",
	}); err == nil {
		t.Fatal("非法 pageToken 应返回错误")
	}
}

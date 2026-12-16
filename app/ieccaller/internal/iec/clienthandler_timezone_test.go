package iec

import (
	"testing"
	"time"
	"zero-service/common/copierx"
	"zero-service/common/iec104/types"

	"github.com/jinzhu/copier"
	"github.com/wendy512/go-iecp5/asdu"
)

// 默认链路时区为 Asia/Shanghai，设备上报的上海墙钟时间在复制后保持原样输出。
func TestCopyBodyTimeKeepsShanghaiWallClock(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("LoadLocation() error = %v", err)
	}
	src := asdu.SinglePointInfo{
		Ioa:   200,
		Value: true,
		Time:  time.Date(2026, time.December, 16, 10, 55, 50, 483000000, loc),
	}

	var dst types.SinglePointInfo
	if err := copier.CopyWithOption(&dst, &src, copierx.Option); err != nil {
		t.Fatalf("CopyWithOption() error = %v", err)
	}
	if dst.Time != "2026-12-16 10:55:50.483" {
		t.Fatalf("body.time = %q, want %q", dst.Time, "2026-12-16 10:55:50.483")
	}
	if dst.Ioa != uint(src.Ioa) || dst.Value != src.Value {
		t.Fatalf("copied fields = %+v, want ioa=%d value=%v", dst, src.Ioa, src.Value)
	}

	zeroDst := types.SinglePointInfo{}
	if err := copier.CopyWithOption(&zeroDst, &asdu.SinglePointInfo{Ioa: 201}, copierx.Option); err != nil {
		t.Fatalf("CopyWithOption() zero time error = %v", err)
	}
	if zeroDst.Time != "" {
		t.Fatalf("zero body.time = %q, want empty", zeroDst.Time)
	}
}

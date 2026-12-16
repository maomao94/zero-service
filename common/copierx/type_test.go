package copierx

import (
	"testing"
	"time"

	"github.com/jinzhu/copier"
)

type timeSource struct {
	Time time.Time
}

type timeTarget struct {
	Time string
}

func TestOptionWithFormatAndTimeZone(t *testing.T) {
	src := timeSource{Time: time.Date(2026, time.December, 16, 10, 55, 50, 483000000, time.UTC)}

	tests := []struct {
		name     string
		option   copier.Option
		wantTime string
	}{
		{
			name:     "default preserves source location",
			option:   OptionWithFormat(TimeFormatMicro),
			wantTime: "2026-12-16 10:55:50.483",
		},
		{
			name:     "empty target timezone preserves source location",
			option:   OptionWithFormatAndTimeZone(TimeFormatMicro, ""),
			wantTime: "2026-12-16 10:55:50.483",
		},
		{
			name:     "converts to target timezone",
			option:   OptionWithFormatAndTimeZone(TimeFormatMicro, "Asia/Shanghai"),
			wantTime: "2026-12-16 18:55:50.483",
		},
		{
			name:     "invalid target timezone returns empty",
			option:   OptionWithFormatAndTimeZone(TimeFormatMicro, "not/a-timezone"),
			wantTime: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dst timeTarget
			if err := copier.CopyWithOption(&dst, &src, tt.option); err != nil {
				t.Fatalf("CopyWithOption() error = %v", err)
			}
			if dst.Time != tt.wantTime {
				t.Fatalf("Time = %q, want %q", dst.Time, tt.wantTime)
			}
		})
	}
}

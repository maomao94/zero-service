package util

import (
	"strings"
	"testing"
)

func TestNormalizeDeviceType(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "blank", input: "  ", want: ""},
		{name: "free text trimmed", input: " 一次设备 ", want: "一次设备"},
		{name: "custom value", input: "保护装置-A", want: "保护装置-A"},
		{name: "too long", input: strings.Repeat("类", DeviceTypeMaxRunes+1), wantErr: true},
		{name: "control char", input: "a\nb", wantErr: true},
		{name: "invalid utf8", input: string([]byte{0xff, 0xfe}), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeDeviceType(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NormalizeDeviceType(%q) error = %v, wantErr=%v", tc.input, err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Fatalf("NormalizeDeviceType(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

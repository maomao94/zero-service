package util

import (
	"strings"
	"testing"
)

func TestIsUnassigned(t *testing.T) {
	cases := []struct {
		name     string
		value    string
		maxBytes int
		want     bool
	}{
		{"empty", "", DeviceIDMaxBytes, true},
		{"blank", "  ", DeviceIDMaxBytes, true},
		{"reserved value", Unassigned, DeviceIDMaxBytes, true},
		{"trimmed reserved value", " " + Unassigned + " ", DeviceIDMaxBytes, true},
		{"normal", "device-1", DeviceIDMaxBytes, false},
		{"exact max length", strings.Repeat("d", DeviceIDMaxBytes), DeviceIDMaxBytes, false},
		{"over max length", strings.Repeat("d", DeviceIDMaxBytes+1), DeviceIDMaxBytes, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsUnassigned(tt.value, tt.maxBytes); got != tt.want {
				t.Fatalf("IsUnassigned(%q, %d) = %v, want %v", tt.value, tt.maxBytes, got, tt.want)
			}
		})
	}
}

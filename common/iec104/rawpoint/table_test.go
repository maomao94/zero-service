package rawpoint

import (
	"testing"

	"zero-service/common/iec104/asdutype"
)

func TestStable(t *testing.T) {
	cases := []struct {
		name       string
		dataType   asdutype.DataType
		wantStable string
		wantColumn string
		wantOK     bool
	}{
		{
			name:       "measured float",
			dataType:   asdutype.MeasuredValueFloat,
			wantStable: StableMeasuredValueFloat,
			wantColumn: "ioa_value",
			wantOK:     true,
		},
		{
			name:       "counter",
			dataType:   asdutype.IntegratedTotals,
			wantStable: StableIntegratedTotals,
			wantColumn: "counter_reading",
			wantOK:     true,
		},
		{
			name:       "protection event",
			dataType:   asdutype.EventOfProtectionEquipment,
			wantStable: StableEventOfProtectionEquipment,
			wantColumn: "event",
			wantOK:     true,
		},
		{
			name:       "packed single point",
			dataType:   asdutype.PackedSinglePointWithSCD,
			wantStable: StablePackedSinglePointWithSCD,
			wantColumn: "scd",
			wantOK:     true,
		},
		{
			name:       "unknown falls back",
			dataType:   asdutype.UNKNOWN,
			wantStable: StableUnknown,
			wantColumn: "",
			wantOK:     true,
		},
		{
			name:     "control direction rejected",
			dataType: asdutype.SetSingleCommand,
			wantOK:   false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stable, column, ok := Stable(c.dataType)
			if ok != c.wantOK {
				t.Fatalf("Stable() ok = %v, want %v", ok, c.wantOK)
			}
			if stable != c.wantStable {
				t.Fatalf("Stable() stable = %q, want %q", stable, c.wantStable)
			}
			if column != c.wantColumn {
				t.Fatalf("Stable() column = %q, want %q", column, c.wantColumn)
			}
		})
	}
}

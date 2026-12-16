package client

import (
	"testing"
	"time"

	"github.com/wendy512/go-iecp5/asdu"
)

func TestClientConfigLocation(t *testing.T) {
	tests := []struct {
		name     string
		timeZone string
		wantName string
	}{
		{name: "default", timeZone: "", wantName: DefaultTimeZone},
		{name: "shanghai", timeZone: "Asia/Shanghai", wantName: "Asia/Shanghai"},
		{name: "utc", timeZone: "UTC", wantName: "UTC"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := ClientConfig{TimeZone: tt.timeZone}
			loc, err := cfg.Location()
			if err != nil {
				t.Fatalf("Location() error = %v", err)
			}
			if loc.String() != tt.wantName {
				t.Fatalf("Location() = %q, want %q", loc.String(), tt.wantName)
			}
		})
	}

	if _, err := (ClientConfig{TimeZone: "not/a-timezone"}).Location(); err == nil {
		t.Fatal("Location() error = nil, want invalid timezone error")
	}
}

func TestNewASDUParamsUsesConfiguredTimeZoneWithoutMutatingGlobal(t *testing.T) {
	params, err := newASDUParams(ClientConfig{TimeZone: "UTC"})
	if err != nil {
		t.Fatalf("newASDUParams() error = %v", err)
	}
	if params.InfoObjTimeZone.String() != "UTC" {
		t.Fatalf("InfoObjTimeZone = %q, want UTC", params.InfoObjTimeZone.String())
	}
	if asdu.ParamsWide.InfoObjTimeZone != time.UTC {
		t.Fatalf("global ParamsWide.InfoObjTimeZone mutated to %v", asdu.ParamsWide.InfoObjTimeZone)
	}
}

func TestNewClientRejectsInvalidTimeZoneAndNormalizesDefault(t *testing.T) {
	base := ClientConfig{
		Host:    "127.0.0.1",
		Port:    2404,
		Station: "station-1",
		LinkKey: "link-a",
	}

	_, err := NewClient(ClientConfig{
		Host:     base.Host,
		Port:     base.Port,
		Station:  base.Station,
		LinkKey:  base.LinkKey,
		TimeZone: "not/a-timezone",
	})
	if err == nil {
		t.Fatal("NewClient() error = nil, want invalid timezone error")
	}

	cli, err := NewClient(base)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	if cli.cfg.TimeZone != DefaultTimeZone {
		t.Fatalf("normalized TimeZone = %q, want %q", cli.cfg.TimeZone, DefaultTimeZone)
	}

	loc, err := cli.cfg.Location()
	if err != nil {
		t.Fatalf("Location() error = %v", err)
	}
	input := time.Date(2026, time.December, 16, 10, 55, 50, 483000000, loc)
	raw := asdu.CP56Time2a(input, loc)
	got := asdu.ParseCP56Time2a(raw, loc)
	if !got.Equal(input) || got.Location().String() != DefaultTimeZone {
		t.Fatalf("parsed = %v (%v), want %v (%v)", got, got.Location(), input, loc)
	}
}

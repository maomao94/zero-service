package client

import (
	"strings"
	"testing"
)

func TestClientConfigValidateStation(t *testing.T) {
	base := ClientConfig{
		Host:    "127.0.0.1",
		Port:    2404,
		Station: "330KV",
		LinkKey: "link-a",
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid config error = %v", err)
	}

	for _, station := range []string{
		"",
		"330 KV",
		"330KV#",
		"330KV+",
		"330/KV",
		"330KV{1}",
		strings.Repeat("a", 65),
	} {
		cfg := base
		cfg.Station = station
		if err := cfg.Validate(); err == nil {
			t.Fatalf("Validate() station=%q error = nil, want error", station)
		}
	}
}

package config

import (
	"strings"
	"testing"

	"zero-service/common/iec104/client"
)

func TestValidateLinkKeys(t *testing.T) {
	build := func(keys ...string) Config {
		servers := make([]IecServerConfig, 0, len(keys))
		for _, k := range keys {
			servers = append(servers, IecServerConfig{ClientConfig: client.ClientConfig{LinkKey: k}})
		}
		return Config{IecServerConfig: servers}
	}

	if err := build("a", "b").ValidateLinkKeys(); err != nil {
		t.Fatalf("unique link keys should pass, got %v", err)
	}
	if err := build("a", "a").ValidateLinkKeys(); err == nil {
		t.Fatal("duplicate link keys should fail")
	}
	if err := build("a", "").ValidateLinkKeys(); err == nil {
		t.Fatal("empty link key should fail")
	}
}

func TestValidateIecServerConfigs(t *testing.T) {
	valid := IecServerConfig{ClientConfig: client.ClientConfig{
		Host: "127.0.0.1", Port: 2404, Station: "330KV", LinkKey: "link-1",
	}}
	if err := (Config{IecServerConfig: []IecServerConfig{valid}}).ValidateIecServerConfigs(); err != nil {
		t.Fatalf("valid config should pass, got %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*client.ClientConfig)
	}{
		{"empty station", func(c *client.ClientConfig) { c.Station = "" }},
		{"station with space", func(c *client.ClientConfig) { c.Station = "330 KV" }},
		{"station with hash", func(c *client.ClientConfig) { c.Station = "330KV#" }},
		{"station with slash", func(c *client.ClientConfig) { c.Station = "330/KV" }},
		{"station with plus", func(c *client.ClientConfig) { c.Station = "330+KV" }},
		{"station with braces", func(c *client.ClientConfig) { c.Station = "330KV{1}" }},
		{"station too long", func(c *client.ClientConfig) { c.Station = strings.Repeat("a", 65) }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid.ClientConfig
			tt.mutate(&cfg)
			servers := IecServerConfig{ClientConfig: cfg}
			if err := (Config{IecServerConfig: []IecServerConfig{servers}}).ValidateIecServerConfigs(); err == nil {
				t.Fatalf("ValidateIecServerConfigs() error = nil, want validation error")
			}
		})
	}
}

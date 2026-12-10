package config

import (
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

package logic

import (
	"errors"
	"strings"
	"testing"
)

func TestMaskDockerHost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		host string
		want string
	}{
		{"tcp://127.0.0.1:2375", "tcp://127.0.0.1:2375"},
		{"unix:///var/run/docker.sock", "unix:///var/run/docker.sock"},
		{"tcp://user:secret@10.0.0.1:2375", "tcp://10.0.0.1:2375"},
	}
	for _, tt := range tests {
		if got := maskDockerHost(tt.host); got != tt.want {
			t.Fatalf("maskDockerHost(%q) = %q, want %q", tt.host, got, tt.want)
		}
	}
}

func TestCleanNodeError(t *testing.T) {
	t.Parallel()

	got := cleanNodeError(errors.New("cannot connect\n to daemon   tcp://127.0.0.1:2375"))
	if strings.Contains(got, "\n") || strings.Contains(got, "  ") {
		t.Fatalf("cleanNodeError() = %q, want single line", got)
	}
}

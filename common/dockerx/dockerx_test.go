package dockerx

import (
	"testing"

	"github.com/docker/docker/api/types/container"
)

func TestParseContainerResourcesUsesCPUPeriod(t *testing.T) {
	t.Parallel()

	resources := ParseContainerResources(container.Resources{CPUQuota: 25000, CPUPeriod: 50000})
	if got := resources["cpu"]; got != "0.50" {
		t.Fatalf("cpu = %q, want %q", got, "0.50")
	}
}

func TestParseContainerResourcesKeepsRawUnits(t *testing.T) {
	t.Parallel()

	resources := ParseContainerResources(container.Resources{
		CPUQuota:          50000,
		Memory:            8589934592,
		CPUShares:         512,
		MemoryReservation: 536870912,
	})
	if got := resources["cpu"]; got != "0.50" {
		t.Fatalf("cpu = %q, want %q", got, "0.50")
	}
	if got := resources["memory"]; got != "8589934592" {
		t.Fatalf("memory = %q, want %q", got, "8589934592")
	}
	if got := resources["cpuRequest"]; got != "0.50" {
		t.Fatalf("cpuRequest = %q, want %q", got, "0.50")
	}
	if got := resources["memoryRequest"]; got != "536870912" {
		t.Fatalf("memoryRequest = %q, want %q", got, "536870912")
	}
}

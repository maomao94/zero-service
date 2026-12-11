package logic

import (
	"testing"

	"github.com/docker/docker/api/types/container"
)

func TestSumBlockIO(t *testing.T) {
	entries := []container.BlkioStatEntry{
		{Op: "Read", Value: 100},
		{Op: "Write", Value: 200},
		{Op: "Sync", Value: 300},
		{Op: "read", Value: 1},
		{Op: "WRITE", Value: 2},
		{Op: "Total", Value: 999},
	}

	read, write := sumBlockIO(entries)
	if read != 101 {
		t.Fatalf("read = %d, want 101", read)
	}
	if write != 202 {
		t.Fatalf("write = %d, want 202", write)
	}
}

func TestSumBlockIOEmpty(t *testing.T) {
	read, write := sumBlockIO(nil)
	if read != 0 || write != 0 {
		t.Fatalf("read/write = %d/%d, want 0/0", read, write)
	}
}

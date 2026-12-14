package logic

import (
	"bytes"
	"encoding/binary"
	"testing"

	"zero-service/app/podengine/podengine"
)

func TestLogCursorRoundTrip(t *testing.T) {
	t.Parallel()

	want := logCursor{Timestamp: "2026-12-11T10:00:00.123456789Z", Checksum: "abc123"}
	got, err := decodeLogCursor(encodeLogCursor(want))
	if err != nil {
		t.Fatalf("decodeLogCursor() error = %v", err)
	}
	if got != want {
		t.Fatalf("decodeLogCursor() = %+v, want %+v", got, want)
	}
	if _, err := decodeLogCursor("not-base64"); err == nil {
		t.Fatal("decodeLogCursor() should reject invalid base64")
	}
}

func TestParseLogEntries(t *testing.T) {
	t.Parallel()

	text := "2026-12-11T10:00:00.000000001Z first line\n" +
		"second line\n" +
		"2026-12-11T10:00:01.000000002Z third line\n"
	entries := parseLogEntries(text)
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}
	if entries[0].Timestamp != "2026-12-11T10:00:00.000000001Z" || entries[0].Line != "first line\nsecond line" {
		t.Fatalf("unexpected first entry: %+v", entries[0])
	}
	if entries[1].Line != "third line" {
		t.Fatalf("unexpected second entry: %+v", entries[1])
	}
}

func TestFilterLogEntriesAfter(t *testing.T) {
	t.Parallel()

	entries := []*podengine.LogEntryPb{
		{Timestamp: "2026-12-11T10:00:00.000000001Z", Line: "a"},
		{Timestamp: "2026-12-11T10:00:01.000000002Z", Line: "b"},
		{Timestamp: "2026-12-11T10:00:02.000000003Z", Line: "c"},
	}
	cursor := logCursor{Timestamp: entries[1].Timestamp, Checksum: logLineChecksum(entries[1].Line)}
	filtered := filterLogEntriesAfter(entries, cursor)
	if len(filtered) != 1 || filtered[0].Line != "c" {
		t.Fatalf("filterLogEntriesAfter() = %+v", filtered)
	}

	// 游标不在窗口内时按时间比较。
	cursor = logCursor{Timestamp: "2026-12-11T09:59:59.000000000Z", Checksum: "missing"}
	filtered = filterLogEntriesAfter(entries, cursor)
	if len(filtered) != 3 {
		t.Fatalf("filterLogEntriesAfter(fallback) = %+v", filtered)
	}
}

func TestTailBuffer(t *testing.T) {
	t.Parallel()

	buffer := newTailBuffer(5)
	if _, err := buffer.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if buffer.Truncated() {
		t.Fatal("buffer should not be truncated yet")
	}
	if _, err := buffer.Write([]byte("defg")); err != nil {
		t.Fatal(err)
	}
	if got := buffer.String(); got != "cdefg" {
		t.Fatalf("buffer.String() = %q, want %q", got, "cdefg")
	}
	if !buffer.Truncated() {
		t.Fatal("buffer should be truncated")
	}
}

func TestReadFramedLogEntries(t *testing.T) {
	t.Parallel()

	data := append(
		logFrame(1, "2026-12-11T10:00:00.000000001Z first\n"),
		logFrame(2, "2026-12-11T10:00:01.000000002Z second\ncontinued\n")...,
	)
	entries, truncated, err := readFramedLogEntries(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("readFramedLogEntries() error = %v", err)
	}
	if truncated {
		t.Fatal("readFramedLogEntries() should not be truncated")
	}
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2", len(entries))
	}
	if entries[0].Line != "first" {
		t.Fatalf("first line = %q", entries[0].Line)
	}
	if entries[1].Line != "second\ncontinued" {
		t.Fatalf("second line = %q", entries[1].Line)
	}
}

func logFrame(stream byte, payload string) []byte {
	header := make([]byte, 8)
	header[0] = stream
	binary.BigEndian.PutUint32(header[4:], uint32(len(payload)))
	return append(header, []byte(payload)...)
}

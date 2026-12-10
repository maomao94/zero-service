package dbx

import (
	"errors"
	"testing"
)

func TestCursorRoundTrip(t *testing.T) {
	token := EncodeCursor("abc")
	value, err := DecodeCursor(token)
	if err != nil || value != "abc" {
		t.Fatalf("DecodeCursor() = %q, %v", value, err)
	}
	if _, err := DecodeCursor("not-base64!"); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("DecodeCursor(invalid) error = %v", err)
	}

	prefixed := EncodePrefixedCursor("s:", "station-1")
	if got, err := DecodePrefixedCursor(prefixed, "s:"); err != nil || got != "station-1" {
		t.Fatalf("DecodePrefixedCursor() = %q, %v", got, err)
	}
	if _, err := DecodePrefixedCursor(prefixed, "l:"); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("DecodePrefixedCursor(wrong prefix) error = %v", err)
	}

	if got, err := DecodeIntCursor(EncodeIntCursor(42)); err != nil || got != 42 {
		t.Fatalf("DecodeIntCursor() = %d, %v", got, err)
	}
	if _, err := DecodeIntCursor(EncodeCursor("-1")); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("DecodeIntCursor(negative) error = %v", err)
	}
}

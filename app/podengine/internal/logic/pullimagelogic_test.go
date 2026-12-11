package logic

import (
	"strings"
	"testing"
)

func TestConsumeImagePullStream(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		payload string
		wantErr string
	}{
		{"progress", `{"status":"Pulling from library/nginx","id":"latest"}` + "\n", ""},
		{"error", `{"error":"manifest unknown"}` + "\n", "manifest unknown"},
		{"error detail", `{"errorDetail":{"message":"denied"}}` + "\n", "denied"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := consumeImagePullStream(strings.NewReader(tt.payload))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("consumeImagePullStream() error = %v", err)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("consumeImagePullStream() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

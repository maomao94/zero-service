package logic

import (
	"context"
	"testing"

	"zero-service/common/authctx"
)

func TestCurrentOperator(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want string
	}{
		{"no identity", context.Background(), ""},
		{"user token", authctx.WithUserID(context.Background(), "user-1"), "user-1"},
		{"open platform app", authctx.WithAppID(context.Background(), "app_1"), "app_1"},
		{
			name: "user wins over app",
			ctx:  authctx.WithAppID(authctx.WithUserID(context.Background(), "user-1"), "app_1"),
			want: "user-1",
		},
		{"blank values ignored", authctx.WithAppID(authctx.WithUserID(context.Background(), "  "), " "), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := currentOperator(tt.ctx); got != tt.want {
				t.Fatalf("currentOperator() = %q, want %q", got, tt.want)
			}
		})
	}
}

package logic

import (
	"context"
	"testing"

	"zero-service/common/authctx"
)

func TestCurrentOperatorSupportsUserIDAndAppID(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want string
	}{
		{name: "user id", ctx: authctx.WithUserID(context.Background(), "user_1"), want: "user_1"},
		{name: "app id", ctx: authctx.WithAppID(context.Background(), "app_1"), want: "app_1"},
		{name: "user id preferred when both present", ctx: authctx.WithAppID(authctx.WithUserID(context.Background(), " user_1 "), "app_1"), want: "user_1"},
		{name: "blank ignored", ctx: authctx.WithAppID(authctx.WithUserID(context.Background(), "  "), " app_1 "), want: "app_1"},
		{name: "missing identity", ctx: context.Background(), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := currentOperator(tt.ctx); got != tt.want {
				t.Fatalf("currentOperator() = %q, want %q", got, tt.want)
			}
		})
	}
}

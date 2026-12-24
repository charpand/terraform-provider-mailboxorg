package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestIntSetting(t *testing.T) {
	const env = "MAILBOXORG_TEST_SETTING"
	tests := []struct {
		name   string
		config types.Int64
		env    string
		want   int64
		fails  bool
	}{
		{name: "default", config: types.Int64Null(), want: 3},
		{name: "environment", config: types.Int64Null(), env: "5", want: 5},
		{name: "configuration wins", config: types.Int64Value(0), env: "5", want: 0},
		{name: "not a number", config: types.Int64Null(), env: "many", fails: true},
		{name: "too low", config: types.Int64Value(-1), fails: true},
		{name: "too high", config: types.Int64Null(), env: "11", fails: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(env, tt.env)
			got, diags := intSetting(tt.config, "max_retries", env, 3, 0, 10)
			if diags.HasError() != tt.fails {
				t.Fatalf("diagnostics: %v", diags)
			}
			if !tt.fails && got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

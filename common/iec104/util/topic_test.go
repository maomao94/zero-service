package util

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"zero-service/common/iec104/types"
)

func topicTestMsg() *types.MsgBody {
	return &types.MsgBody{
		Host:    "10.0.0.1",
		Port:    2404,
		Station: "SITE_A",
		Coa:     1,
		PointId: "h1abc_xyz",
		Pm:      &types.PointMapping{DeviceId: "device-1", Ext1: "alarm"},
		MetaData: map[string]any{
			"line": "L1",
		},
	}
}

// CompileTopic 只拒绝语法错误；字段名是否存在于类型上由 text/template 在执行期
// 通过反射校验，Parse 阶段不会失败。
func TestCompileTopic(t *testing.T) {
	tmpl, err := CompileTopic("iec/asdu/{{.Host}}/{{.Port}}")
	if err != nil {
		t.Fatalf("valid pattern compile failed: %v", err)
	}
	if tmpl.Pattern() != "iec/asdu/{{.Host}}/{{.Port}}" {
		t.Fatalf("unexpected pattern: %q", tmpl.Pattern())
	}

	if _, err := CompileTopic("iec/asdu/{{.Host}"); err == nil {
		t.Fatal("unclosed action should fail to compile")
	}
	if _, err := CompileTopic("iec/asdu/{{.Host | nonexistentFunc}}"); err == nil {
		t.Fatal("undefined function should fail to compile")
	}

	// 字段名大小写错误语法合法，Parse 能过，执行期才报错。
	wrongField, err := CompileTopic("iec/asdu/{{.host}}")
	if err != nil {
		t.Fatalf("wrong field name should still compile: %v", err)
	}
	if _, err := wrongField.Generate(topicTestMsg()); err == nil {
		t.Fatal("wrong field name should fail at generate")
	}
}

// 预编译后的模板渲染结果必须与迁移前的 GenerateTopic 完全一致。
func TestTopicTemplateGenerateMatchesGenerateTopic(t *testing.T) {
	patterns := []string{
		"iec/asdu",
		"iec/asdu/{{.Host}}/{{.Port}}",
		"iec/asdu/{{.Station}}/{{.AsduTypeId}}",
		"iec/asdu/device/{{.Pm.DeviceId}}",
		"iec/asdu/ext/{{.MetaData.line}}/{{.PointId}}",
	}

	data := topicTestMsg()
	data.AsduTypeId = 1
	for _, pattern := range patterns {
		tmpl, err := CompileTopic(pattern)
		if err != nil {
			t.Fatalf("compile %q failed: %v", pattern, err)
		}
		got, gotErr := tmpl.Generate(data)
		want, wantErr := GenerateTopic(pattern, data)
		if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Fatalf("pattern %q error mismatch: got %v, want %v", pattern, gotErr, wantErr)
		}
		if got != want {
			t.Fatalf("pattern %q result mismatch: got %q, want %q", pattern, got, want)
		}
	}
}

// 渲染结果仍要做 MQTT topic 合法性校验，动态值引入的非法字符不能放过。
func TestTopicTemplateGenerateValidatesResult(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		mutate  func(*types.MsgBody)
		wantErr string
	}{
		{
			name:    "wildcard plus in dynamic value",
			pattern: "iec/asdu/{{.Host}}",
			mutate:  func(d *types.MsgBody) { d.Host = "a/+b" },
			wantErr: "invalid topic pattern",
		},
		{
			name:    "wildcard hash in dynamic value",
			pattern: "iec/asdu/{{.Host}}",
			mutate:  func(d *types.MsgBody) { d.Host = "a/#b" },
			wantErr: "invalid topic pattern",
		},
		{
			name:    "consecutive slashes from empty field",
			pattern: "iec/asdu/{{.Station}}/x",
			mutate:  func(d *types.MsgBody) { d.Station = "" },
			wantErr: "invalid topic: contains consecutive slashes",
		},
		{
			name:    "starts with slash",
			pattern: "/iec/asdu",
			wantErr: "invalid topic: starts with slash",
		},
		{
			name:    "ends with slash",
			pattern: "iec/asdu/",
			wantErr: "invalid topic: ends with slash",
		},
		{
			name:    "empty topic",
			pattern: "{{.Station}}",
			mutate:  func(d *types.MsgBody) { d.Station = "" },
			wantErr: "invalid topic: topic is empty",
		},
		{
			name:    "nul in dynamic value",
			pattern: "iec/asdu/{{.Station}}",
			mutate:  func(d *types.MsgBody) { d.Station = "SITE\x00A" },
			wantErr: "invalid topic: contains invalid character U+0000",
		},
		{
			name:    "control character in dynamic value",
			pattern: "iec/asdu/{{.Station}}",
			mutate:  func(d *types.MsgBody) { d.Station = "SITE\nA" },
			wantErr: "invalid topic: contains invalid character U+000A",
		},
		{
			name:    "invalid utf8 in dynamic value",
			pattern: "iec/asdu/{{.Station}}",
			mutate:  func(d *types.MsgBody) { d.Station = string([]byte{0xff, 0xfe}) },
			wantErr: "invalid topic: not valid UTF-8",
		},
		{
			name:    "topic exceeds max bytes",
			pattern: "iec/asdu/{{.Station}}",
			mutate:  func(d *types.MsgBody) { d.Station = strings.Repeat("a", 65536) },
			wantErr: "invalid topic: exceeds 65535 bytes",
		},
		{
			name:    "valid special characters are allowed",
			pattern: "iec/asdu/{{.Station}}/{{.Pm.DeviceId}}/{{.Pm.Ext1}}",
			mutate: func(d *types.MsgBody) {
				d.Station = "330KV_站点-1.2:3"
				d.Pm.DeviceId = "device@$1"
				d.Pm.Ext1 = "alarm%"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := CompileTopic(tt.pattern)
			if err != nil {
				t.Fatalf("compile %q failed: %v", tt.pattern, err)
			}
			data := topicTestMsg()
			if tt.mutate != nil {
				tt.mutate(data)
			}
			got, err := tmpl.Generate(data)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got == "" {
					t.Fatal("generated topic is empty")
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("unexpected error: got %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidateTopicSegment(t *testing.T) {
	valid := []string{"330KV", "station-001", "站点-1_A", "__unassigned__"}
	for _, value := range valid {
		if err := ValidateTopicSegment("station", value, StationMaxBytes); err != nil {
			t.Fatalf("ValidateTopicSegment(%q) error = %v", value, err)
		}
	}

	invalid := []struct {
		name  string
		value string
	}{
		{"empty", ""},
		{"space", "station 001"},
		{"leading space", " station001"},
		{"slash", "station/001"},
		{"plus", "station+001"},
		{"hash", "station#001"},
		{"braces", "station{{001}}"},
		{"newline", "station\n001"},
		{"nul", "station\x00001"},
		{"invalid utf8", string([]byte{0xff, 0xfe})},
		{"too long", strings.Repeat("a", StationMaxBytes+1)},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateTopicSegment("station", tt.value, StationMaxBytes); err == nil {
				t.Fatalf("ValidateTopicSegment(%q) error = nil, want error", tt.value)
			}
		})
	}
}

func TestTopicTemplateGenerateNilData(t *testing.T) {
	tmpl, err := CompileTopic("iec/asdu/{{.Host}}")
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	if _, err := tmpl.Generate(nil); err == nil {
		t.Fatal("nil msg body should return error")
	}
}

// 预编译模板会在多个推送协程间共享，并发执行必须安全。
func TestTopicTemplateGenerateConcurrent(t *testing.T) {
	tmpl, err := CompileTopic("iec/asdu/{{.Station}}/{{.Host}}/{{.Port}}")
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	want := "iec/asdu/SITE_A/10.0.0.1/2404"

	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				got, genErr := tmpl.Generate(topicTestMsg())
				if genErr != nil {
					errs <- genErr
					return
				}
				if got != want {
					errs <- fmt.Errorf("unexpected topic: %q", got)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func BenchmarkTopicTemplateGenerate(b *testing.B) {
	data := topicTestMsg()
	data.AsduTypeId = 1
	patterns := []string{
		"iec/asdu",
		"iec/asdu/{{.Station}}/{{.AsduTypeId}}",
		"iec/asdu/{{.Station}}/{{.Coa}}",
		"iec/asdu/device/{{.Pm.DeviceId}}",
		"iec/asdu/ext/{{.Pm.Ext1}}",
	}
	templates := make([]TopicTemplate, 0, len(patterns))
	for _, pattern := range patterns {
		tmpl, err := CompileTopic(pattern)
		if err != nil {
			b.Fatal(err)
		}
		templates = append(templates, tmpl)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, tmpl := range templates {
			if _, err := tmpl.Generate(data); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkGenerateTopicParseEveryCall(b *testing.B) {
	data := topicTestMsg()
	data.AsduTypeId = 1
	patterns := []string{
		"iec/asdu",
		"iec/asdu/{{.Station}}/{{.AsduTypeId}}",
		"iec/asdu/{{.Station}}/{{.Coa}}",
		"iec/asdu/device/{{.Pm.DeviceId}}",
		"iec/asdu/ext/{{.Pm.Ext1}}",
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, pattern := range patterns {
			if _, err := GenerateTopic(pattern, data); err != nil {
				b.Fatal(err)
			}
		}
	}
}

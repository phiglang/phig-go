package phig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestConformance(t *testing.T) {
	const testdataDir = "testdata"

	entries, err := os.ReadDir(testdataDir)
	if err != nil {
		t.Skip("testdata directory not found:", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".phig") {
			continue
		}
		testName := strings.TrimSuffix(name, ".phig")
		t.Run(testName, func(t *testing.T) {
			phigData, err := os.ReadFile(filepath.Join(testdataDir, name))
			if err != nil {
				t.Fatal(err)
			}

			if strings.HasSuffix(testName, "_FAIL") {
				var v Value
				if err := Unmarshal(phigData, &v); err == nil {
					t.Fatalf("expected parse error, got: %+v", v)
				}
				return
			}

			jsonData, err := os.ReadFile(filepath.Join(testdataDir, testName+".json"))
			if err != nil {
				t.Fatal(err)
			}

			var v Value
			if err := Unmarshal(phigData, &v); err != nil {
				t.Fatalf("parse error: %s", err)
			}

			var expected any
			if err := json.Unmarshal(jsonData, &expected); err != nil {
				t.Fatalf("json parse error: %s", err)
			}

			actual := v.toAny()
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("mismatch\nactual:   %#v\nexpected: %#v", actual, expected)
			}
		})
	}
}

func TestRoundtrip(t *testing.T) {
	type Tls struct {
		Cert string `phig:"cert"`
		Key  string `phig:"key"`
	}
	type Server struct {
		Host string `phig:"host"`
		Port uint16 `phig:"port"`
		Tls  Tls    `phig:"tls"`
	}
	type Pool struct {
		Min uint32 `phig:"min"`
		Max uint32 `phig:"max"`
	}
	type Db struct {
		Url  string `phig:"url"`
		Pool Pool   `phig:"pool"`
	}
	type Config struct {
		Name   string   `phig:"name"`
		Tags   []string `phig:"tags"`
		Server Server   `phig:"server"`
		Db     Db       `phig:"db"`
	}

	input := `name "My App"
tags [web production v2]
server {
  host 0.0.0.0
  port 8080
  tls {
    cert /etc/ssl/cert.pem
    key /etc/ssl/key.pem
  }
}
db {
  url "postgres://localhost/primary"
  pool { min 2; max 10 }
}
`
	var cfg Config
	if err := Unmarshal([]byte(input), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "My App" {
		t.Fatalf("Name = %q, want %q", cfg.Name, "My App")
	}
	if cfg.Server.Port != 8080 {
		t.Fatalf("Port = %d, want 8080", cfg.Server.Port)
	}
	if cfg.Db.Pool.Max != 10 {
		t.Fatalf("Pool.Max = %d, want 10", cfg.Db.Pool.Max)
	}
	if len(cfg.Tags) != 3 || cfg.Tags[0] != "web" {
		t.Fatalf("Tags = %v", cfg.Tags)
	}

	data, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}

	var cfg2 Config
	if err := Unmarshal(data, &cfg2); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg, cfg2) {
		t.Fatalf("roundtrip mismatch\noriginal:  %+v\nroundtrip: %+v", cfg, cfg2)
	}
}

func TestUnmarshalValue(t *testing.T) {
	var v Value
	if err := Unmarshal([]byte("name foo\ntags [a b c]"), &v); err != nil {
		t.Fatal(err)
	}

	name, ok := v.Get("name")
	if !ok || name.Str != "foo" {
		t.Fatalf("name = %v", name)
	}

	tags, ok := v.Get("tags")
	if !ok || len(tags.List) != 3 || tags.List[0].Str != "a" {
		t.Fatalf("tags = %v", tags)
	}
}

func TestMarshalMap(t *testing.T) {
	m := map[string]string{"a": "1", "b": "2"}
	data, err := Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	// Keys are sorted alphabetically for Go maps.
	if string(data) != "a 1\nb 2\n" {
		t.Fatalf("unexpected output: %q", data)
	}
}

func TestMarshalQuotedStrings(t *testing.T) {
	type Config struct {
		Msg string `phig:"msg"`
	}
	data, err := Marshal(Config{Msg: "hello world"})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "msg \"hello world\"\n" {
		t.Fatalf("unexpected: %q", data)
	}
}

func TestMarshalEscapeSequences(t *testing.T) {
	type Config struct {
		Msg string `phig:"msg"`
	}
	data, err := Marshal(Config{Msg: "line1\nline2"})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "msg \"line1\\nline2\"\n" {
		t.Fatalf("unexpected: %q", data)
	}
}

func TestMarshalEmpty(t *testing.T) {
	type Config struct{}
	data, err := Marshal(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "" {
		t.Fatalf("expected empty output, got %q", data)
	}
}

func TestMarshalNbspQuoted(t *testing.T) {
	type Config struct {
		Name string `phig:"name"`
	}
	data, err := Marshal(Config{Name: "foo\u00a0bar"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, `"`) {
		t.Fatalf("nbsp value must be quoted: %q", s)
	}
	var cfg2 Config
	if err := Unmarshal(data, &cfg2); err != nil {
		t.Fatal(err)
	}
	if cfg2.Name != "foo\u00a0bar" {
		t.Fatalf("roundtrip mismatch: got %q", cfg2.Name)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []string{
		`x "unterminated`,
		`x [unclosed`,
		`x {unclosed`,
		`a 1; a 2`,
		`x "\q"`,
	}
	for _, tc := range tests {
		var v Value
		if err := Unmarshal([]byte(tc), &v); err == nil {
			t.Errorf("expected error for %q, got %+v", tc, v)
		}
	}
}

func TestBoolFields(t *testing.T) {
	type Config struct {
		Debug   bool `phig:"debug"`
		Verbose bool `phig:"verbose"`
	}
	var cfg Config
	if err := Unmarshal([]byte("debug true\nverbose false"), &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.Debug || cfg.Verbose {
		t.Fatalf("got %+v", cfg)
	}
}

func TestFloatFields(t *testing.T) {
	type Config struct {
		Rate float64 `phig:"rate"`
	}
	var cfg Config
	if err := Unmarshal([]byte("rate 3.14"), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Rate != 3.14 {
		t.Fatalf("Rate = %f, want 3.14", cfg.Rate)
	}
}

func TestOptionalFields(t *testing.T) {
	type Config struct {
		Name    string  `phig:"name"`
		Debug   *bool   `phig:"debug"`
		Workers *int    `phig:"workers"`
		Extra   *string `phig:"extra"`
	}
	var cfg Config
	if err := Unmarshal([]byte("name app\nworkers 4"), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "app" {
		t.Fatalf("Name = %q", cfg.Name)
	}
	if cfg.Debug != nil {
		t.Fatalf("Debug = %v, want nil", cfg.Debug)
	}
	if cfg.Workers == nil || *cfg.Workers != 4 {
		t.Fatalf("Workers = %v", cfg.Workers)
	}
	if cfg.Extra != nil {
		t.Fatalf("Extra = %v, want nil", cfg.Extra)
	}
}

func TestUnmarshalMapStringAny(t *testing.T) {
	var m map[string]any
	if err := Unmarshal([]byte("name foo\ntags [a b]"), &m); err != nil {
		t.Fatal(err)
	}
	if m["name"] != "foo" {
		t.Fatalf("name = %v", m["name"])
	}
	tags, ok := m["tags"].([]any)
	if !ok || len(tags) != 2 || tags[0] != "a" {
		t.Fatalf("tags = %v", m["tags"])
	}
}

func TestOmitempty(t *testing.T) {
	type Config struct {
		Name  string   `phig:"name"`
		Debug bool     `phig:"debug,omitempty"`
		Tags  []string `phig:"tags,omitempty"`
	}
	data, err := Marshal(Config{Name: "app"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if s != "name app\n" {
		t.Fatalf("unexpected: %q", s)
	}
}

func TestStructTag(t *testing.T) {
	type Config struct {
		AppName string `phig:"app_name"`
		Skip    string `phig:"-"`
		Port    int    `phig:"port"`
	}
	cfg := Config{AppName: "myapp", Skip: "ignored", Port: 3000}
	data, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Contains(s, "Skip") || strings.Contains(s, "ignored") {
		t.Fatalf("skipped field present: %q", s)
	}
	if !strings.Contains(s, "app_name myapp") {
		t.Fatalf("renamed field missing: %q", s)
	}
}

func TestValueEqual(t *testing.T) {
	a := Value{Kind: MapKind, Pairs: []KeyValue{
		{Key: "x", Value: Value{Kind: StringKind, Str: "1"}},
	}}
	b := Value{Kind: MapKind, Pairs: []KeyValue{
		{Key: "x", Value: Value{Kind: StringKind, Str: "1"}},
	}}
	if !a.Equal(b) {
		t.Fatal("expected equal")
	}
	b.Pairs[0].Value.Str = "2"
	if a.Equal(b) {
		t.Fatal("expected not equal")
	}
}

func TestMarshalTopLevelReject(t *testing.T) {
	if _, err := Marshal("hello"); err == nil {
		t.Fatal("expected error for string")
	}
	if _, err := Marshal([]string{"a"}); err == nil {
		t.Fatal("expected error for slice")
	}
	if _, err := Marshal(nil); err == nil {
		t.Fatal("expected error for nil")
	}
}

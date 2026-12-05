package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConfig_GetMostRecentAuditFile(t *testing.T) {
	type fields struct {
		AuditDir string
	}
	tests := []struct {
		name    string
		fields  fields
		want    string
		wantErr bool
	}{
		{
			name: "happy case",
			fields: fields{
				AuditDir: "../../contrib/testcases/audit",
			},
			want:    "../../contrib/testcases/audit/audit_20260214_221305.json",
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Config{
				AuditDir: tt.fields.AuditDir,
			}
			got, err := c.GetMostRecentAuditFile()
			if (err != nil) != tt.wantErr {
				t.Errorf("GetMostRecentAuditFile() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("GetMostRecentAuditFile() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsSubPath(t *testing.T) {
	tests := []struct {
		parent, path string
		want         bool
	}{
		{"/loot", "/loot", true},
		{"/loot", "/loot/trash", true},
		{"/loot", "/loot-trash", false},
		{"/loot", "/trash", false},
		{"/loot/sub", "/loot", false},
		{"/loot", "/loot/..trash", true},
	}
	for _, tt := range tests {
		got, err := IsSubPath(tt.parent, tt.path)
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("IsSubPath(%q, %q) = %v, want %v", tt.parent, tt.path, got, tt.want)
		}
	}
}

func TestLoadConfig_CacheResults(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want bool
	}{
		{"defaults to true", "loot_dir: /loot\n", true},
		{"can be disabled", "loot_dir: /loot\ncache_results: false\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			c, err := LoadConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			if c.CacheExternalApis != tt.want {
				t.Errorf("expected CacheExternalApis = %v, got %v", tt.want, c.CacheExternalApis)
			}
		})
	}
}

func TestLoadConfig_Serve(t *testing.T) {
	tests := map[string]ServeConfig{
		"loot_dir: /tmp\n": {Listen: DefaultServeListen},
		"serve:\n  read_only: true\n  base_path: /barnacle\n  allowed_hosts: [media.example.com]\n": {
			Listen: DefaultServeListen, ReadOnly: true, BasePath: "/barnacle", AllowedHosts: []string{"media.example.com"},
		},
		"serve:\n  listen: \"[::1]:9000\"\n": {Listen: "[::1]:9000"},
	}
	for in, want := range tests {
		f := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(f, []byte(in), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := LoadConfig(f)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(c.Serve, want) {
			t.Errorf("%q: got %+v, want %+v", in, c.Serve, want)
		}
	}
}

func TestServeConfig_ValidateListen(t *testing.T) {
	for listen, valid := range map[string]bool{
		"127.0.0.1:8080": true, ":8080": true, "[::1]:8080": true, "localhost:80": true,
		"8080": false, "host:99999": false, "host:http": false, "": false,
	} {
		if err := (ServeConfig{Listen: listen}).ValidateListen(); (err == nil) != valid {
			t.Errorf("ValidateListen(%q) = %v, want valid=%v", listen, err, valid)
		}
	}
}

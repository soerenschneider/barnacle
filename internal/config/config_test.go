package config

import (
	"os"
	"path/filepath"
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

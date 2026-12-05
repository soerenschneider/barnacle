package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestSimpleAudit_IsAuditIdentical(t *testing.T) {
	type fields struct {
		Version            string
		Timestamp          time.Time
		DirectoriesCreated []string
		FilesMoved         []FileMove
		FilesDeleted       []string
		Errors             []string
	}
	type args struct {
		other string
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   bool
	}{
		{
			name: "empty audits are identical",
			fields: fields{
				Version:            "1.0.0",
				Timestamp:          time.Now(),
				DirectoriesCreated: []string{},
				FilesMoved:         []FileMove{},
				FilesDeleted:       []string{},
				Errors:             []string{},
			},
			args: args{
				other: "../../contrib/testcases/audit/audit_20260214_221305.json",
			},
			want: true,
		},
		{
			name: "empty",
			fields: fields{
				Version:            "1.0.0",
				Timestamp:          time.Now(),
				DirectoriesCreated: []string{},
				FilesMoved:         []FileMove{},
				FilesDeleted:       []string{},
				Errors:             []string{},
			},
			args: args{
				other: "../../contrib/testcases/audit/audit_20260214_221231.json",
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sa := &SimpleAudit{
				Version:            tt.fields.Version,
				Timestamp:          tt.fields.Timestamp,
				DirectoriesCreated: tt.fields.DirectoriesCreated,
				FilesMoved:         tt.fields.FilesMoved,
				FilesDeleted:       tt.fields.FilesDeleted,
				Errors:             tt.fields.Errors,
			}
			if got := sa.IsAuditIdentical(tt.args.other); got != tt.want {
				t.Errorf("IsAuditIdentical() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSimpleAudit_EqualIgnoringTimestamp(t *testing.T) {
	type fields struct {
		Version            string
		Timestamp          time.Time
		DirectoriesCreated []string
		FilesMoved         []FileMove
		FilesDeleted       []string
		Errors             []string
	}
	type args struct {
		b SimpleAudit
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   bool
	}{
		{
			name: "equal everything except timestamp",
			fields: fields{
				Version:            "1",
				Timestamp:          time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC),
				DirectoriesCreated: []string{"dir1"},
				FilesMoved: []FileMove{
					{From: "a.txt", To: "b.txt"},
				},
				FilesDeleted: []string{"old.txt"},
				Errors:       []string{},
			},
			args: args{
				b: SimpleAudit{
					Version:            "1",
					Timestamp:          time.Date(2026, 2, 2, 10, 0, 0, 0, time.UTC), // different
					DirectoriesCreated: []string{"dir1"},
					FilesMoved: []FileMove{
						{From: "a.txt", To: "b.txt"},
					},
					FilesDeleted: []string{"old.txt"},
					Errors:       []string{},
				},
			},
			want: true,
		},
		{
			name: "different directories",
			fields: fields{
				Version:            "1",
				DirectoriesCreated: []string{"dir1"},
			},
			args: args{
				b: SimpleAudit{
					Version:            "1",
					DirectoriesCreated: []string{"dir2"},
				},
			},
			want: false,
		},
		{
			name: "different files moved",
			fields: fields{
				FilesMoved: []FileMove{
					{From: "a.txt", To: "b.txt"},
				},
			},
			args: args{
				b: SimpleAudit{
					FilesMoved: []FileMove{
						{From: "a.txt", To: "c.txt"},
					},
				},
			},
			want: false,
		},
		{
			name: "different files deleted",
			fields: fields{
				FilesDeleted: []string{"a.txt"},
			},
			args: args{
				b: SimpleAudit{
					FilesDeleted: []string{"b.txt"},
				},
			},
			want: false,
		},
		{
			name: "different errors",
			fields: fields{
				Errors: []string{"err1"},
			},
			args: args{
				b: SimpleAudit{
					Errors: []string{"err2"},
				},
			},
			want: false,
		},
		{
			name:   "both empty",
			fields: fields{},
			args: args{
				b: SimpleAudit{},
			},
			want: true,
		},
		{
			name: "same elements different order (order matters)",
			fields: fields{
				DirectoriesCreated: []string{"a", "b"},
			},
			args: args{
				b: SimpleAudit{
					DirectoriesCreated: []string{"b", "a"},
				},
			},
			want: false, // change to true if you later ignore order
		},
		{
			name: "different version should be unequal",
			fields: fields{
				Version: "1",
			},
			args: args{
				b: SimpleAudit{
					Version: "2",
				},
			},
			want: false,
		},
		{
			name: "nil vs empty slices not treated equal",
			fields: fields{
				DirectoriesCreated: nil,
			},
			args: args{
				b: SimpleAudit{
					DirectoriesCreated: []string{},
				},
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &SimpleAudit{
				Version:            tt.fields.Version,
				Timestamp:          tt.fields.Timestamp,
				DirectoriesCreated: tt.fields.DirectoriesCreated,
				FilesMoved:         tt.fields.FilesMoved,
				FilesDeleted:       tt.fields.FilesDeleted,
				Errors:             tt.fields.Errors,
			}
			if got := a.EqualIgnoringTimestamp(tt.args.b); got != tt.want {
				t.Errorf("EqualIgnoringTimestamp() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSimpleAudit_Write(t *testing.T) {
	dir := t.TempDir()
	// unreadable audits are skipped when numbering
	if err := os.WriteFile(filepath.Join(dir, "audit_20260101_000000.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	when := time.Date(2026, 11, 28, 20, 15, 0, 0, time.Local) //nolint:gosmopolitan // file names use local time
	files := make([]string, 0, 3)
	for i := range 3 {
		a := NewSimpleAudit()
		a.Timestamp = when
		a.AddFilesMoved(FileMove{From: "a", To: strconv.Itoa(i)})
		file, err := a.Write(dir)
		if err != nil {
			t.Fatal(err)
		}
		if a.Seq != int64(i+1) {
			t.Errorf("audit %d: got seq %d", i, a.Seq)
		}
		files = append(files, filepath.Base(file))
	}

	// written in the same second, the later audits must not overwrite the first one
	want := []string{"audit_20261128_201500.json", "audit_20261128_201501.json", "audit_20261128_201502.json"}
	if !slices.Equal(files, want) {
		t.Fatalf("got %v, want %v", files, want)
	}
	for i, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f)) //nolint:gosec // test file
		if err != nil {
			t.Fatal(err)
		}
		var a SimpleAudit
		if err = json.Unmarshal(data, &a); err != nil || a.Seq != int64(i+1) || a.FilesMoved[0].To != strconv.Itoa(i) {
			t.Errorf("%s: unexpected content %s", f, data)
		}
	}
}

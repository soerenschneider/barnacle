package model

import "testing"

func TestMediaInfo_GetDirectoryName(t *testing.T) {
	type fields struct {
		Episode int
		Season  int
		Title   string
		Year    int
	}
	tests := []struct {
		name   string
		fields fields
		want   string
	}{
		{
			name: "movie, with year",
			fields: fields{
				Episode: 0,
				Season:  0,
				Title:   "Movie Title",
				Year:    2020,
			},
			want: "Movie Title (2020)",
		},
		{
			name: "movie",
			fields: fields{
				Episode: 0,
				Season:  0,
				Title:   "Movie Title",
				Year:    0,
			},
			want: "Movie Title",
		},
		{
			name: "tv show without year",
			fields: fields{
				Episode: 0,
				Season:  0,
				Title:   "The Simpsons",
				Year:    0,
			},
			want: "The Simpsons",
		},
		{
			name: "tv show with year",
			fields: fields{
				Episode: 0,
				Season:  0,
				Title:   "The Simpsons",
				Year:    1992,
			},
			want: "The Simpsons (1992)",
		},
		{
			name: "tv show with year and seasons",
			fields: fields{
				Episode: 1,
				Season:  5,
				Title:   "The Simpsons",
				Year:    1992,
			},
			want: "The Simpsons (1992)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mi := VideoMetadata{
				Episode: tt.fields.Episode,
				Season:  tt.fields.Season,
				Title:   tt.fields.Title,
				Year:    tt.fields.Year,
			}
			if got := mi.GetDirectoryName(); got != tt.want {
				t.Errorf("GetDirectoryName() = %v, want %v", got, tt.want)
			}
			if got := mi.GetDirectoryName(); got != tt.want {
				t.Errorf("second GetDirectoryName() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_humanSize(t *testing.T) {
	type args struct {
		n int64
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{"zero", args{0}, "0 B"},
		{"one byte", args{1}, "1 B"},
		{"under 1KB", args{1023}, "1023 B"},
		{"exactly 1KB", args{1024}, "1.0 KB"},
		{"1.5KB", args{1536}, "1.5 KB"},
		{"exactly 1MB", args{1048576}, "1.0 MB"},
		{"1.5MB", args{1572864}, "1.5 MB"},
		{"exactly 1GB", args{1073741824}, "1.0 GB"},
		{"almost 2GB", args{1900000000}, "1.8 GB"},
		{"exactly 2GB", args{2147483648}, "2.0 GB"},
		{"exactly 1TB", args{1099511627776}, "1.0 TB"},
		{"exactly 1PB", args{1125899906842624}, "1.0 PB"},
		{"exactly 1EB", args{1152921504606846976}, "1.0 EB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := humanSize(tt.args.n); got != tt.want {
				t.Errorf("humanSize() = %v, want %v", got, tt.want)
			}
		})
	}
}

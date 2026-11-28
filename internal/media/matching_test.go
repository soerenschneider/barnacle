package media

import (
	"reflect"
	"testing"

	"github.com/soerenschneider/barnacle/internal/model"
)

func TestDirectoryContent_MatchSubtitles(t *testing.T) {
	type fields struct {
		TotalSize             int64
		Path                  string
		Files                 []*model.FileInfo
		FilesByMediaType      map[model.MediaType][]string
		RelativeSizeByContent map[model.MediaType]float64
		AbsoluteSizeByContent map[model.MediaType]int64
		RelativeSizeByFile    map[string]float64
		AbsoluteSizeByFile    map[string]int64
	}
	tests := []struct {
		name   string
		fields fields
		want   map[string]string
	}{
		{
			name: "matching file names, no language code",
			fields: fields{
				FilesByMediaType: map[model.MediaType][]string{
					model.MediaTypeSubtitles: {"Movie (2024).srt"},
					model.MediaTypeMovies:    {"Movie (2024).mkv"},
				},
			},
			want: map[string]string{
				"Movie (2024).srt": "Movie (2024).mkv",
			},
		},
		{
			name: "matching file names, no language code, case insensitive",
			fields: fields{
				FilesByMediaType: map[model.MediaType][]string{
					model.MediaTypeSubtitles: {"movie (2024).srt"},
					model.MediaTypeMovies:    {"MOVIE (2024).mkv"},
				},
			},
			want: map[string]string{
				"movie (2024).srt": "MOVIE (2024).mkv",
			},
		},
		{
			name: "matching file names, short language code",
			fields: fields{
				FilesByMediaType: map[model.MediaType][]string{
					model.MediaTypeSubtitles: {"Movie (2024).de.srt"},
					model.MediaTypeMovies:    {"Movie (2024).mkv"},
				},
			},
			want: map[string]string{
				"Movie (2024).de.srt": "Movie (2024).mkv",
			},
		},
		{
			name: "matching file names, short language code, multiple matches",
			fields: fields{
				FilesByMediaType: map[model.MediaType][]string{
					model.MediaTypeSubtitles: {"Movie (2024).de.srt", "Movie (2024).en.srt"},
					model.MediaTypeMovies:    {"Movie (2024).mkv"},
				},
			},
			want: map[string]string{
				"Movie (2024).de.srt": "Movie (2024).mkv",
				"Movie (2024).en.srt": "Movie (2024).mkv",
			},
		},
		{
			name: "no matching file names, only single video and single subtitle",
			fields: fields{
				FilesByMediaType: map[model.MediaType][]string{
					model.MediaTypeSubtitles: {"de.srt"},
					model.MediaTypeMovies:    {"Movie (2024).mkv"},
				},
			},
			want: map[string]string{
				"de.srt": "Movie (2024).mkv",
			},
		},
		{
			name: "no matching file names, only single video and two subtitle files with different language codes",
			fields: fields{
				FilesByMediaType: map[model.MediaType][]string{
					model.MediaTypeSubtitles: {"subtitle.de.srt", "subtitle.en.srt"},
					model.MediaTypeMovies:    {"Movie (2024).mkv"},
				},
			},
			want: map[string]string{
				"subtitle.de.srt": "Movie (2024).mkv",
				"subtitle.en.srt": "Movie (2024).mkv",
			},
		},
		{
			name: "show and movie with the same name, show takes precedence",
			fields: fields{
				FilesByMediaType: map[model.MediaType][]string{
					model.MediaTypeSubtitles: {"Title (2024).srt"},
					model.MediaTypeShows:     {"Title (2024).mkv"},
					model.MediaTypeMovies:    {"title (2024).mp4"},
				},
			},
			want: map[string]string{
				"Title (2024).srt": "Title (2024).mkv",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dc := &model.DirectoryContent{
				SizeInfo: model.SizeInformation{
					TotalSize:             tt.fields.TotalSize,
					AbsoluteSizeByContent: tt.fields.AbsoluteSizeByContent,
					AbsoluteSizeByFile:    tt.fields.AbsoluteSizeByFile,
				},
				Path:             tt.fields.Path,
				Files:            tt.fields.Files,
				FilesByMediaType: tt.fields.FilesByMediaType,
			}
			if got := MatchSubtitles(dc); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("MatchSubtitles() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_amountOfMultilingualSubtitles(t *testing.T) {
	type args struct {
		subtitles []string
	}
	tests := []struct {
		name string
		args args
		want int
	}{
		{
			name: "two multilingual subtitles for one video",
			args: args{subtitles: []string{"subtitle.de.srt", "subtitle.en.srt"}},
			want: 1,
		},
		{
			name: "two multilingual subtitles for two videos",
			args: args{subtitles: []string{"foo.de.srt", "bar.en.srt"}},
			want: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := amountOfMultilingualSubtitles(tt.args.subtitles); got != tt.want {
				t.Errorf("amountOfMultilingualSubtitles() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAdaptSubtitleName(t *testing.T) {
	type args struct {
		video    string
		subtitle string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "provide only subtitle ext",
			args: args{
				video:    "Arrival (2016).mkv",
				subtitle: "srt",
			},
			want: "Arrival (2016).srt",
		},
		{
			name: "test with full subtitle name",
			args: args{
				video:    "Arrival (2016).mkv",
				subtitle: "arrival.srt",
			},
			want: "Arrival (2016).srt",
		},
		{
			name: "",
			args: args{
				video:    "Arrival (2016).mkv",
				subtitle: "arrival.de.srt",
			},
			want: "Arrival (2016).de.srt",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AdaptSubtitleName(tt.args.video, tt.args.subtitle); got != tt.want {
				t.Errorf("AdaptSubtitleName() = %v, want %v", got, tt.want)
			}
		})
	}
}

// floatEquals checks if two floats are equal within a tolerance.
func floatEquals(a, b, tolerance float64) bool {
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return diff < tolerance
}

func Test_compareLibraryItems(t *testing.T) {
	type args struct {
		queryTitle   string
		queryYear    int
		libraryTitle string
		libraryYear  int
		dir          string
	}
	tests := []struct {
		name string
		args args
		want libraryItemScore
	}{
		{
			name: "exact match same year",
			args: args{
				queryTitle:   "The Dark Knight",
				queryYear:    2008,
				libraryTitle: "The Dark Knight",
				libraryYear:  2008,
				dir:          "/movies/the-dark-knight",
			},
			want: libraryItemScore{
				Dir:   "/movies/the-dark-knight",
				Score: 1.0, // 0.85*1.0 + 0.15*1.0
			},
		},
		{
			name: "exact title match year off by 1",
			args: args{
				queryTitle:   "Inception",
				queryYear:    2010,
				libraryTitle: "Inception",
				libraryYear:  2011,
				dir:          "/movies/inception",
			},
			want: libraryItemScore{
				Dir:   "/movies/inception",
				Score: 0.85*1.0 + 0.15*(1.0-1.0/15.0),
			},
		},
		{
			name: "exact title match year off by 15 - zero year score",
			args: args{
				queryTitle:   "Inception",
				queryYear:    2000,
				libraryTitle: "Inception",
				libraryYear:  2015,
				dir:          "/movies/inception",
			},
			want: libraryItemScore{
				Dir:   "/movies/inception",
				Score: 0.85 * 1.0, // yearScore = 0
			},
		},
		{
			name: "exact title match year off by more than 15 - year score floored at 0",
			args: args{
				queryTitle:   "Inception",
				queryYear:    2000,
				libraryTitle: "Inception",
				libraryYear:  2020,
				dir:          "/movies/inception",
			},
			want: libraryItemScore{
				Dir:   "/movies/inception",
				Score: 0.85 * 1.0, // yearScore clamped to 0
			},
		},
		{
			name: "completely different titles same year",
			args: args{
				queryTitle:   "Batman",
				queryYear:    2008,
				libraryTitle: "Superman",
				libraryYear:  2008,
				dir:          "/movies/superman",
			},
			want: libraryItemScore{
				Dir:   "/movies/superman",
				Score: 0.46875,
			},
		},
		{
			name: "case insensitive title match",
			args: args{
				queryTitle:   "the dark knight",
				queryYear:    2008,
				libraryTitle: "The Dark Knight",
				libraryYear:  2008,
				dir:          "/movies/the-dark-knight",
			},
			want: libraryItemScore{
				Dir:   "/movies/the-dark-knight",
				Score: 1.0,
			},
		},
		{
			name: "empty dir is preserved",
			args: args{
				queryTitle:   "Inception",
				queryYear:    2010,
				libraryTitle: "Inception",
				libraryYear:  2010,
				dir:          "",
			},
			want: libraryItemScore{
				Dir:   "",
				Score: 1.0,
			},
		},
		{
			name: "both years zero treated as same year",
			args: args{
				queryTitle:   "Inception",
				queryYear:    0,
				libraryTitle: "Inception",
				libraryYear:  0,
				dir:          "/movies/inception",
			},
			want: libraryItemScore{
				Dir:   "/movies/inception",
				Score: 1.0,
			},
		},
		{
			name: "partial title match same year",
			args: args{
				queryTitle:   "Dark Knight",
				queryYear:    2008,
				libraryTitle: "The Dark Knight",
				libraryYear:  2008,
				dir:          "/movies/the-dark-knight",
			},
			want: libraryItemScore{
				Dir:   "/movies/the-dark-knight",
				Score: 0.8038461538461538,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := compareLibraryItems(tt.args.queryTitle, tt.args.queryYear, tt.args.libraryTitle, tt.args.libraryYear, tt.args.dir); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("compareLibraryItems() = %v, want %v", got, tt.want)
			}
		})
	}
}

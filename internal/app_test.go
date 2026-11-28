package internal

import (
	"reflect"
	"testing"

	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/model"
)

func Test_addMatchedSubtitles(t *testing.T) {
	type args struct {
		plannedChanges   *model.PlannedChanges
		matchedSubtitles map[string]string
	}
	tests := []struct {
		name    string
		args    args
		want    *model.PlannedChanges
		wantErr bool
	}{
		{
			name: "easy case",
			args: args{
				plannedChanges: &model.PlannedChanges{
					FilesToMove: map[string]string{
						"Movie (2024).mkv": "/dest/movies/Movie (2024)",
					},
					FilesToDelete: nil,
				},
				matchedSubtitles: map[string]string{
					"Movie (2024).srt": "Movie (2024).mkv",
				},
			},
			want: &model.PlannedChanges{
				FilesToMove: map[string]string{
					"Movie (2024).mkv": "/dest/movies/Movie (2024)",
					"Movie (2024).srt": "/dest/movies/Movie (2024)/Movie (2024).srt",
				},
				FilesToDelete: []string{},
			},
		},
		{
			name: "name of subtitle and movie do not match",
			args: args{
				plannedChanges: &model.PlannedChanges{
					FilesToMove: map[string]string{
						"Movie (2024).mkv": "/dest/movies/Movie (2024)",
					},
					FilesToDelete: nil,
				},
				matchedSubtitles: map[string]string{
					"subtitle.srt": "Movie (2024).mkv",
				},
			},
			want: &model.PlannedChanges{
				FilesToMove: map[string]string{
					"Movie (2024).mkv": "/dest/movies/Movie (2024)",
					"subtitle.srt":     "/dest/movies/Movie (2024)/Movie (2024).srt",
				},
				FilesToDelete: []string{},
			},
		},
		{
			name: "name of subtitle and movie do not match, lang",
			args: args{
				plannedChanges: &model.PlannedChanges{
					FilesToMove: map[string]string{
						"Movie (2024).mkv": "/dest/movies/Movie (2024)",
					},
					FilesToDelete: nil,
				},
				matchedSubtitles: map[string]string{
					"subtitle.de.srt": "Movie (2024).mkv",
				},
			},
			want: &model.PlannedChanges{
				FilesToMove: map[string]string{
					"Movie (2024).mkv": "/dest/movies/Movie (2024)",
					"subtitle.de.srt":  "/dest/movies/Movie (2024)/Movie (2024).de.srt",
				},
				FilesToDelete: []string{},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := addMatchedSubtitles(tt.args.plannedChanges, tt.args.matchedSubtitles)
			if (err != nil) != tt.wantErr {
				t.Errorf("addMatchedSubtitles() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got = %#v\nwant = %#v", got, tt.want)
				t.Errorf("addMatchedSubtitles() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestApp_computeMovieDestination(t *testing.T) {
	type args struct {
		library  string
		fileInfo *model.FileInfo
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "Simple case",
			args: args{
				library: "../contrib/testcases/library/movies",
				fileInfo: &model.FileInfo{
					Name:             "This Movie (2025).mkv",
					FullPath:         "/loot/This Movie (2025).mkv",
					GuessedMediaType: model.MediaTypeMovies,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Title: "This Movie",
						Year:  2025,
					}},
				},
			},
			want:    "../contrib/testcases/library/movies/This Movie (2025)/This Movie (2025).mkv",
			wantErr: false,
		},
		{
			name: "Simple case, movie does not exist in library",
			args: args{
				library: "../contrib/testcases/library/movies",
				fileInfo: &model.FileInfo{
					Name:             "big_buck_bunny_720p_h264.mov",
					FullPath:         "/loot/big_buck_bunny_720p_h264.mov",
					GuessedMediaType: model.MediaTypeMovies,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Title: "Big Buck Bunny",
						Year:  2008,
					}},
				},
			},
			want:    "../contrib/testcases/library/movies/Big Buck Bunny (2008)/big_buck_bunny_720p_h264.mov",
			wantErr: false,
		},
		{
			name: "Simple case, movie does exist in library",
			args: args{
				library: "../contrib/testcases/library/movies",
				fileInfo: &model.FileInfo{
					Name:             "Dual.2022.1080p.WEBRip.x264-RARBG.mp4",
					FullPath:         "/loot/Dual.2022.1080p.WEBRip.x264-RARBG.mp4",
					GuessedMediaType: model.MediaTypeMovies,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Title: "Dual",
						Year:  2022,
					}},
				},
			},
			want:    "../contrib/testcases/library/movies/Dual (2022)/Dual.2022.1080p.WEBRip.x264-RARBG.mp4",
			wantErr: false,
		},
		{
			name: "Similar movie names with close years",
			args: args{
				library: "../contrib/testcases/library/movies",
				fileInfo: &model.FileInfo{
					Name:             "Scream 1996 (1080p x265 10bit Tigole).mkv",
					FullPath:         "/loot/Scream 1996 (1080p x265 10bit Tigole).mkv",
					GuessedMediaType: model.MediaTypeMovies,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Title: "Scream",
						Year:  1996,
					}},
				},
			},
			want:    "../contrib/testcases/library/movies/Scream (1996)/Scream 1996 (1080p x265 10bit Tigole).mkv",
			wantErr: false,
		},
		{
			name: "Test for replacement of problematic characters",
			args: args{
				library: "../contrib/testcases/library/movies",
				fileInfo: &model.FileInfo{
					Name:             "28.Years.Later.The.Bone.Temple.2026.mp4",
					FullPath:         "/loot/28.Years.Later.The.Bone.Temple.2026.mp4",
					GuessedMediaType: model.MediaTypeMovies,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Title: "28 Years Later: The Bone Temple",
						Year:  2026,
					}},
				},
			},
			want:    "../contrib/testcases/library/movies/28 Years Later_ The Bone Temple (2026)/28.Years.Later.The.Bone.Temple.2026.mp4",
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := computeMovieDestination(tt.args.library, tt.args.fileInfo)
			if (err != nil) != tt.wantErr {
				t.Errorf("computeMovieDestination() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("computeMovieDestination() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestApp_computeShowDestination(t *testing.T) {
	type args struct {
		library  string
		fileInfo *model.FileInfo
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{
			name: "Existing library dir: Ignore the (different) year in the metadata as we found a good match",
			args: args{
				library: "../contrib/testcases/library/shows",
				fileInfo: &model.FileInfo{
					Name:             "The Simpsons S12E01.mkv",
					FullPath:         "/loot/The Simpsons S12E01.mkv",
					GuessedMediaType: model.MediaTypeShows,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Episode: 1,
						Season:  12,
						Title:   "The Simpsons",
						Year:    2015,
					}},
				},
			},
			want:    "../contrib/testcases/library/shows/The Simpsons (2020)/S12/The Simpsons S12E01.mkv",
			wantErr: false,
		},
		{
			name: "Two matching dir libraries, pick the one closest to the year in the metadata",
			args: args{
				library: "../contrib/testcases/library/shows",
				fileInfo: &model.FileInfo{
					Name:             "The Simpsons S12E01.mkv",
					FullPath:         "/loot/The Simpsons S12E01.mkv",
					GuessedMediaType: model.MediaTypeShows,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Episode: 1,
						Season:  12,
						Title:   "The Simpsons",
						Year:    2000,
					}},
				},
			},
			want:    "../contrib/testcases/library/shows/The Simpsons (1989)/S12/The Simpsons S12E01.mkv",
			wantErr: false,
		},
		{
			name: "Simple case, filename contains year",
			args: args{
				library: "../contrib/testcases/library/shows",
				fileInfo: &model.FileInfo{
					Name:             "The Simpsons S12E01 (1992).mkv",
					FullPath:         "/loot/The Simpsons S12E01 (1992).mkv",
					GuessedMediaType: model.MediaTypeShows,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Episode: 1,
						Season:  12,
						Title:   "The Simpsons",
						Year:    1992,
					}},
				},
			},
			want:    "../contrib/testcases/library/shows/The Simpsons (1989)/S12/The Simpsons S12E01 (1992).mkv",
			wantErr: false,
		},
		{
			name: "Simple case",
			args: args{
				library: "../contrib/testcases/library/shows",
				fileInfo: &model.FileInfo{
					Name:             "The.Simpsons.S12E01.1992.mkv",
					FullPath:         "/loot/The.Simpsons.S12E01.1992.mkv",
					GuessedMediaType: model.MediaTypeShows,
					Metadata: model.MediaMetadata{Video: &model.VideoMetadata{
						Episode: 1,
						Season:  12,
						Title:   "The Simpsons",
						Year:    1992,
					}},
				},
			},
			want:    "../contrib/testcases/library/shows/The Simpsons (1989)/S12/The.Simpsons.S12E01.1992.mkv",
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := computeShowDestination(tt.args.library, tt.args.fileInfo)
			if (err != nil) != tt.wantErr {
				t.Errorf("computeShowDestination() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("computeShowDestination() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestApp_PlanChanges(t *testing.T) {
	type fields struct {
		config *config.Config
	}
	type args struct {
		content *model.DirectoryContent
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		assert func(t *testing.T, got *model.PlannedChanges)
	}{
		{
			name: "unknown media type should be deleted",
			fields: fields{
				config: &config.Config{},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads",
					Files: []*model.FileInfo{
						{
							Name:             "file.bin",
							FullPath:         "/downloads/file.bin",
							GuessedMediaType: model.MediaTypeUnknown,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasDelete("/downloads/file.bin") {
					t.Error("expected file to be scheduled for delete")
				}
			},
		},
		{
			name: "video media type should be deleted",
			fields: fields{
				config: &config.Config{},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads",
					Files: []*model.FileInfo{
						{
							Name:             "clip.mp4",
							FullPath:         "/downloads/clip.mp4",
							GuessedMediaType: model.MediaTypeVideos,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasDelete("/downloads/clip.mp4") {
					t.Error("expected video file to be scheduled for delete")
				}
			},
		},
		{
			name: "music should be moved to music base dir",
			fields: fields{
				config: &config.Config{
					MusicBaseDir: "/media/music",
				},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads",
					Files: []*model.FileInfo{
						{
							Name:             "song.mp3",
							FullPath:         "/downloads/song.mp3",
							GuessedMediaType: model.MediaTypeMusic,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasMove("/downloads/song.mp3", "/media/music") {
					t.Error("expected music file to be scheduled for move to music dir")
				}
			},
		},
		{
			name: "ebook should be moved to ebooks base dir",
			fields: fields{
				config: &config.Config{
					EbooksBaseDir: "/media/books",
				},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads",
					Files: []*model.FileInfo{
						{
							Name:             "book.epub",
							FullPath:         "/downloads/book.epub",
							GuessedMediaType: model.MediaTypeEbooks,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasMove("/downloads/book.epub", "/media/books") {
					t.Error("expected ebook file to be scheduled for move to ebooks dir")
				}
			},
		},
		{
			name: "small movie file relative to largest should be deleted",
			fields: fields{
				config: &config.Config{
					MoviesBaseDir: "../contrib/testcases/library/movies",
				},
			},
			args: args{
				content: &model.DirectoryContent{
					Path:          "/downloads",
					IsTopLevelDir: false,
					Files: []*model.FileInfo{
						{
							Name:             "movie.mkv",
							FullPath:         "/downloads/movie.mkv",
							GuessedMediaType: model.MediaTypeMovies,
							SizeBytes:        10,
							Metadata: model.MediaMetadata{
								Video: &model.VideoMetadata{},
							},
						},
						{
							Name:      "big.mkv",
							FullPath:  "/downloads/big.mkv",
							SizeBytes: 2000,
							Metadata: model.MediaMetadata{
								Video: &model.VideoMetadata{},
							},
						},
					},
					SizeInfo: model.SizeInformation{
						TotalSize: 2010,
						AbsoluteSizeByFile: map[string]int64{
							"movie.mkv": 10,
							"big.mkv":   2000,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasDelete("/downloads/movie.mkv") {
					t.Error("expected small movie file to be deleted")
				}
			},
		},
		{
			name: "image in movie dir should be deleted when screenshots disabled",
			fields: fields{
				config: &config.Config{
					KeepVideoScreenshots: false,
				},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads",
					Files: []*model.FileInfo{
						{
							Name:             "movie.mkv",
							FullPath:         "/downloads/movie.mkv",
							GuessedMediaType: model.MediaTypeShows,
							SizeBytes:        100000,
						},
						{
							Name:             "poster.jpg",
							FullPath:         "/downloads/poster.jpg",
							GuessedMediaType: model.MediaTypeImages,
							SizeBytes:        10,
						},
					},
					SizeInfo: model.SizeInformation{
						AbsoluteSizeByContent: map[model.MediaType]int64{
							model.MediaTypeShows:  10000,
							model.MediaTypeImages: 10,
						},
						TotalSize: 100010,
						// Make mainType resolve to movies in your GetMainType mock/stub if needed
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasDelete("/downloads/poster.jpg") {
					t.Error("expected image to be deleted when screenshots disabled")
				}
			},
		},
		{
			name: "unknown files in download without recognized content should be trashed",
			fields: fields{
				config: &config.Config{TrashDir: "/trash"},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads/release",
					Files: []*model.FileInfo{
						{
							Name:             "file.bin",
							FullPath:         "/downloads/release/file.bin",
							GuessedMediaType: model.MediaTypeUnknown,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasTrash("/downloads/release/file.bin") || got.HasDelete("/downloads/release/file.bin") {
					t.Errorf("expected file to be scheduled for trash, got %+v", got)
				}
			},
		},
		{
			name: "unknown files in download with recognized content should be deleted",
			fields: fields{
				config: &config.Config{TrashDir: "/trash", MusicBaseDir: "/media/music"},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads/release",
					Files: []*model.FileInfo{
						{
							Name:             "song.mp3",
							FullPath:         "/downloads/release/song.mp3",
							GuessedMediaType: model.MediaTypeMusic,
						},
						{
							Name:             "release.nfo",
							FullPath:         "/downloads/release/release.nfo",
							GuessedMediaType: model.MediaTypeUnknown,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasDelete("/downloads/release/release.nfo") || got.HasTrash("/downloads/release/release.nfo") {
					t.Errorf("expected file to be scheduled for delete, got %+v", got)
				}
			},
		},
		{
			name: "unknown files in top level dir should be trashed",
			fields: fields{
				config: &config.Config{TrashDir: "/trash", MusicBaseDir: "/media/music"},
			},
			args: args{
				content: &model.DirectoryContent{
					Path:          "/downloads",
					IsTopLevelDir: true,
					Files: []*model.FileInfo{
						{
							Name:             "song.mp3",
							FullPath:         "/downloads/song.mp3",
							GuessedMediaType: model.MediaTypeMusic,
						},
						{
							Name:             "file.bin",
							FullPath:         "/downloads/file.bin",
							GuessedMediaType: model.MediaTypeUnknown,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasTrash("/downloads/file.bin") || got.HasDelete("/downloads/file.bin") {
					t.Errorf("expected file to be scheduled for trash, got %+v", got)
				}
			},
		},
		{
			name: "download with filtered content should be trashed as a whole",
			fields: fields{
				config: &config.Config{TrashDir: "/trash", MusicBaseDir: "/media/music", AdultContent: config.AdultContentTrash},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads/release",
					Files: []*model.FileInfo{
						{
							Name:             "scene.mp4",
							FullPath:         "/downloads/release/scene.mp4",
							GuessedMediaType: model.MediaTypeFiltered,
						},
						{
							Name:             "release.nfo",
							FullPath:         "/downloads/release/release.nfo",
							GuessedMediaType: model.MediaTypeUnknown,
						},
						{
							Name:             "song.mp3",
							FullPath:         "/downloads/release/song.mp3",
							GuessedMediaType: model.MediaTypeMusic,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				for _, f := range []string{"/downloads/release/scene.mp4", "/downloads/release/release.nfo", "/downloads/release/song.mp3"} {
					if !got.HasTrash(f) {
						t.Errorf("expected %s to be scheduled for trash, got %+v", f, got)
					}
				}
				if len(got.FilesToMove) != 0 || len(got.FilesToDelete) != 0 {
					t.Errorf("expected no other changes, got %+v", got)
				}
			},
		},
		{
			name: "download with filtered content should be deleted as a whole",
			fields: fields{
				config: &config.Config{TrashDir: "/trash", MusicBaseDir: "/media/music", AdultContent: config.AdultContentDelete},
			},
			args: args{
				content: &model.DirectoryContent{
					Path: "/downloads/release",
					Files: []*model.FileInfo{
						{
							Name:             "scene.mp4",
							FullPath:         "/downloads/release/scene.mp4",
							GuessedMediaType: model.MediaTypeFiltered,
						},
						{
							Name:             "release.nfo",
							FullPath:         "/downloads/release/release.nfo",
							GuessedMediaType: model.MediaTypeUnknown,
						},
						{
							Name:             "song.mp3",
							FullPath:         "/downloads/release/song.mp3",
							GuessedMediaType: model.MediaTypeMusic,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				for _, f := range []string{"/downloads/release/scene.mp4", "/downloads/release/release.nfo", "/downloads/release/song.mp3"} {
					if !got.HasDelete(f) {
						t.Errorf("expected %s to be scheduled for delete, got %+v", f, got)
					}
				}
				if len(got.FilesToMove) != 0 || len(got.FilesToTrash) != 0 {
					t.Errorf("expected no other changes, got %+v", got)
				}
			},
		},
		{
			name: "filtered file in top level dir should be deleted despite trash dir",
			fields: fields{
				config: &config.Config{TrashDir: "/trash", MusicBaseDir: "/media/music", AdultContent: config.AdultContentDelete},
			},
			args: args{
				content: &model.DirectoryContent{
					Path:          "/downloads",
					IsTopLevelDir: true,
					Files: []*model.FileInfo{
						{
							Name:             "scene.mp4",
							FullPath:         "/downloads/scene.mp4",
							GuessedMediaType: model.MediaTypeFiltered,
						},
						{
							Name:             "song.mp3",
							FullPath:         "/downloads/song.mp3",
							GuessedMediaType: model.MediaTypeMusic,
						},
					},
				},
			},
			assert: func(t *testing.T, got *model.PlannedChanges) {
				t.Helper()
				if !got.HasDelete("/downloads/scene.mp4") || got.HasTrash("/downloads/scene.mp4") {
					t.Errorf("expected filtered file to be deleted, got %+v", got)
				}
				if !got.HasMove("/downloads/song.mp3", "/media/music") {
					t.Errorf("expected other files in top level dir to be unaffected, got %+v", got)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &App{
				config: tt.fields.config,
			}
			got := a.PlanChanges(tt.args.content)
			tt.assert(t, got)
		})
	}
}

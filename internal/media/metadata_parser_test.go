package media

import (
	"reflect"
	"testing"

	"github.com/soerenschneider/barnacle/internal/model"
)

func TestParseMediaInfo(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     model.VideoMetadata
	}{
		{
			name:     "Breaking Bad s02ep11 720p brrip.sujaidr.mkv",
			filename: "Breaking Bad s02ep11 720p brrip.sujaidr.mkv",
			want: model.VideoMetadata{
				Episode:    11,
				Season:     2,
				Title:      "Breaking Bad",
				Year:       0,
				Quality:    "BRRip",
				Resolution: "720p",
			},
		},
		{
			name:     "Breaking.Bad.S01E03.1080p.BluRay.x265-RARBG.mp4",
			filename: "Breaking.Bad.S01E03.1080p.BluRay.x265-RARBG.mp4",
			want: model.VideoMetadata{
				Episode:    3,
				Season:     1,
				Title:      "Breaking Bad",
				Year:       0,
				Quality:    "BluRay",
				Resolution: "1080p",
				Codec:      "hevc",
			},
		},
		{
			name:     "Breaking.Bad.S01E03.1080p.BluRay.x264-RARBG.mp4",
			filename: "Breaking.Bad.S01E03.1080p.BluRay.x264-RARBG.mp4",
			want: model.VideoMetadata{
				Episode:    3,
				Season:     1,
				Title:      "Breaking Bad",
				Year:       0,
				Quality:    "BluRay",
				Resolution: "1080p",
				Codec:      "avc",
			},
		},
		{
			name:     "Stranger.Things.S03E08.1080p.NF.WEBRip.DDP5.1.x265-NTG.mkv",
			filename: "Stranger.Things.S03E08.1080p.NF.WEBRip.DDP5.1.x265-NTG.mkv",
			want: model.VideoMetadata{
				Title:      "Stranger Things",
				Season:     3,
				Episode:    8,
				Resolution: "1080p",
				Quality:    "WEBRip",
				Codec:      "hevc",
			},
		},
		{
			name:     "Friends.1994.S01E01.360p.DVDRip.XviD.mkv",
			filename: "Friends.1994.S01E01.360p.DVDRip.XviD.mkv",
			want: model.VideoMetadata{
				Title:      "Friends",
				Year:       1994,
				Season:     1,
				Episode:    1,
				Resolution: "360p",
				Quality:    "DVDRip",
				Codec:      "xvid",
			},
		},
		{
			name:     "Game_of_Thrones_S02E09_HDTV_720p.mp4",
			filename: "Game_of_Thrones_S02E09_HDTV_720p.mp4",
			want: model.VideoMetadata{
				Title:      "Game of Thrones",
				Season:     2,
				Episode:    9,
				Resolution: "720p",
				Quality:    "HDTV",
			},
		},
		{
			name:     "Movie.Title.2019.1080p.BluRay.mkv",
			filename: "Movie.Title.2019.1080p.BluRay.mkv",
			want: model.VideoMetadata{
				Title:      "Movie Title",
				Year:       2019,
				Resolution: "1080p",
				Quality:    "BluRay",
			},
		},
		{
			name:     "Anime.Series.E12.720p.WEB-DL.x264.mkv",
			filename: "Anime.Series.E12.720p.WEB-DL.x264.mkv",
			want: model.VideoMetadata{
				Title:      "Anime Series",
				Episode:    12,
				Resolution: "720p",
				Quality:    "WEB-DL",
				Codec:      "avc",
			},
		},
		{
			name:     "File.without.episode.info.1080p.BluRay.mkv",
			filename: "File.without.episode.info.1080p.BluRay.mkv",
			want: model.VideoMetadata{
				Title:      "File without episode info",
				Resolution: "1080p",
				Quality:    "BluRay",
			},
		},
		{
			name:     "Blade Runner 2049 2017 1080p Bluray x265 10Bit AAC 7.1 - GetSchwifty.mkv",
			filename: "Blade Runner 2049 2017 1080p Bluray x265 10Bit AAC 7.1 - GetSchwifty.mkv",
			want: model.VideoMetadata{
				Title:      "Blade Runner 2049",
				Resolution: "1080p",
				Quality:    "BluRay",
				Year:       2017,
				Codec:      "hevc",
			},
		},
		{
			name:     "Scrap filepath",
			filename: "/path/to/movies/scifi/Blade Runner 2049 2017 1080p Bluray x265 10Bit AAC 7.1 - GetSchwifty.mkv",
			want: model.VideoMetadata{
				Title:      "Blade Runner 2049",
				Resolution: "1080p",
				Quality:    "BluRay",
				Year:       2017,
				Codec:      "hevc",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseMediaInfo(tt.filename)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseMediaInfo(%q) = %+v, want %+v", tt.filename, got, tt.want)
			}
		})
	}
}

package media

import (
	"testing"

	"github.com/soerenschneider/barnacle/internal/model"
)

func Test_parseBitrate(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  float64
	}{
		{"Valid Mbps integer", "10mbps", 10},
		{"Valid Mbps float", "12.5mbps", 12.5},
		{"Uppercase suffix", "20MBPS", 20},
		{"Leading/trailing spaces", " 30mbps ", 30},
		{"Invalid string", "abc", 0},
		{"No suffix", "40", 40},
		{"Empty string", "", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseBitrate(tt.input)
			if got != tt.want {
				t.Errorf("parseBitrate(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func Test_parseResolution(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int
	}{
		{"Numeric 1080p", "1080p", 1080},
		{"Numeric 720p", "720p", 720},
		{"Numeric 480p", "480p", 480},
		{"4K alias", "4k", 2160},
		{"UHD alias", "uhd", 2160},
		{"2K alias", "2k", 1440},
		{"FHD alias", "fhd", 1080},
		{"HD alias", "hd", 720},
		{"SD alias", "sd", 480},
		{"Uppercase alias", "FHD", 1080},
		{"Spaces around", " 1080p ", 1080},
		{"Invalid string fallback", "abc", 720},
		{"Empty string fallback", "", 720},
		{"No suffix numeric", "1440", 1440},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseResolution(tt.input)
			if got != tt.want {
				t.Errorf("parseResolution(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// Fuzz testing.
func Fuzz_parseResolution(f *testing.F) {
	corpus := []string{
		"1080p", "720p", "4k", "uhd", "abc", "", "1440", " FHD ",
	}

	for _, c := range corpus {
		f.Add(c)
	}

	f.Fuzz(func(_ *testing.T, input string) {
		_ = parseResolution(input) // just ensure no panic
	})
}

func TestHeuristicVideoCategorizer_guessRuntimeBySize(t *testing.T) {
	type fields struct {
		config *BitrateConfig
	}
	type args struct {
		fileSizeBytes int64
		info          model.VideoMetadata
	}
	tests := []struct {
		name   string
		fields fields
		args   args
		want   model.MediaType
	}{
		{
			name: "movie",
			args: args{
				fileSizeBytes: 1610612736,
				info: model.VideoMetadata{
					Title:      "Title",
					Quality:    "BRRip",
					Resolution: "1080p",
					Codec:      "hevc",
					Bitrate:    "",
				},
			},
			want: model.MediaTypeMovies,
		},
		{
			name: "other video",
			args: args{
				fileSizeBytes: 610612736,
				info: model.VideoMetadata{
					Title:      "Title",
					Quality:    "BRRip",
					Resolution: "1080p",
					Codec:      "hevc",
					Bitrate:    "",
				},
			},
			want: model.MediaTypeVideos,
		},
		{
			name: "custom bitrates are used",
			fields: fields{
				config: &BitrateConfig{
					CodecEfficiency: map[string]float64{"avc": 1, "vp9": 0.5, "hevc": 0.4, "av1": 0.3},
					// ten times the default bitrates make the movie from above too small for its runtime
					ResolutionBitrates: map[string]float64{"4k": 200, "1080p": 70, "720p": 45, "480p": 25},
				},
			},
			args: args{
				fileSizeBytes: 1610612736,
				info: model.VideoMetadata{
					Title:      "Title",
					Quality:    "BRRip",
					Resolution: "1080p",
					Codec:      "hevc",
					Bitrate:    "",
				},
			},
			want: model.MediaTypeVideos,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewHeuristicVideoCategorizer(tt.fields.config)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.guessByFileMetadataAndSize(tt.args.fileSizeBytes, tt.args.info); got != tt.want {
				t.Errorf("guessByFileMetadataAndSize() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateBitrateConfig(t *testing.T) {
	type args struct {
		cfg *BitrateConfig
	}

	validCfg := &BitrateConfig{
		CodecEfficiency: map[string]float64{
			"h264": 1.0,
			"vp9":  0.8,
			"h265": 0.6,
			"av1":  0.4,
		},
		ResolutionBitrates: map[string]float64{
			"4k":    20,
			"1080p": 8,
			"720p":  4,
			"480p":  2,
		},
	}

	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name:    "valid config",
			args:    args{cfg: validCfg},
			wantErr: false,
		},
		{
			name:    "nil config",
			args:    args{cfg: nil},
			wantErr: true,
		},
		{
			name: "missing resolution",
			args: args{
				cfg: &BitrateConfig{
					CodecEfficiency: validCfg.CodecEfficiency,
					ResolutionBitrates: map[string]float64{
						"4k":    20,
						"1080p": 8,
						"720p":  4,
						// missing 480p
					},
				},
			},
			wantErr: true,
		},
		{
			name: "wrong resolution order",
			args: args{
				cfg: &BitrateConfig{
					CodecEfficiency: validCfg.CodecEfficiency,
					ResolutionBitrates: map[string]float64{
						"4k":    5, // too low
						"1080p": 8,
						"720p":  4,
						"480p":  2,
					},
				},
			},
			wantErr: true,
		},
		{
			name: "missing codec",
			args: args{
				cfg: &BitrateConfig{
					CodecEfficiency: map[string]float64{
						"h264": 1.0,
						"vp9":  0.8,
						"h265": 0.6,
						// missing av1
					},
					ResolutionBitrates: validCfg.ResolutionBitrates,
				},
			},
			wantErr: true,
		},
		{
			name: "wrong codec order",
			args: args{
				cfg: &BitrateConfig{
					CodecEfficiency: map[string]float64{
						"h264": 1.0,
						"vp9":  0.9,
						"h265": 0.95, // should be lower than vp9
						"av1":  0.4,
					},
					ResolutionBitrates: validCfg.ResolutionBitrates,
				},
			},
			wantErr: true,
		},
		{
			name: "accept codec aliases avc/hevc",
			args: args{
				cfg: &BitrateConfig{
					CodecEfficiency: map[string]float64{
						"avc":  1.0,
						"vp9":  0.8,
						"hevc": 0.6,
						"av1":  0.4,
					},
					ResolutionBitrates: validCfg.ResolutionBitrates,
				},
			},
			wantErr: false,
		},
		{
			name: "codec map nil",
			args: args{
				cfg: &BitrateConfig{
					CodecEfficiency:    nil,
					ResolutionBitrates: validCfg.ResolutionBitrates,
				},
			},
			wantErr: true,
		},
		{
			name: "resolution map nil",
			args: args{
				cfg: &BitrateConfig{
					CodecEfficiency: validCfg.CodecEfficiency,
				},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateBitrateConfig(tt.args.cfg); (err != nil) != tt.wantErr {
				t.Errorf("ValidateBitrateConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewHeuristicVideoCategorizer_keepsConfig(t *testing.T) {
	cfg := &BitrateConfig{
		CodecEfficiency:    map[string]float64{"avc": 1, "vp9": 0.5, "hevc": 0.4, "av1": 0.3},
		ResolutionBitrates: map[string]float64{"4k": 20, "1080p": 7, "720p": 4.5, "480p": 2.5},
	}
	if _, err := NewHeuristicVideoCategorizer(cfg); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.CodecEfficiency["hevc"]; !ok {
		t.Error("the passed config was modified")
	}
}

package media

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"strconv"
	"strings"

	"github.com/soerenschneider/barnacle/internal/model"
)

const (
	moveDurationGuessedThresholdSeconds = 3000

	codecH264 = "h264"
	codecH265 = "h265"
	codecVP9  = "vp9"
	codecAV1  = "av1"

	// Codec efficiency relative to H.264 (1.0 = baseline).
	codecEfficiencyAV1  = 0.35
	codecEfficiencyH265 = 0.4
	codecEfficiencyVP9  = 0.55
	codecEfficiencyH264 = 1.0

	// Expected bitrates in Mbps for H.264 at different resolutions.
	bitrateMbps4k    = 20.0
	bitrateMbps1080p = 7.0
	bitrateMbps720p  = 4.5
	bitrateMbps480p  = 2.5

	bitsPerByte    = 8
	bitsPerMegabit = 1_000_000

	kbpsToMbps = 0.001
	mbpsToMbps = 1.0
	gbpsToMbps = 1000.0

	resolutionHeight4k    = 2160
	resolutionHeight2k    = 1440
	resolutionHeight1080p = 1080
	resolutionHeight720p  = 720
	resolutionHeight480p  = 480

	// Height assumed when the resolution can not be parsed.
	defaultResolutionHeight = resolutionHeight720p
)

var (
	requiredResolutions = []string{"4k", "1080p", "720p", "480p"}
	requiredCodecs      = []string{codecH264, codecVP9, codecH265, codecAV1}

	DefaultBitrateConfig = &BitrateConfig{
		CodecEfficiency: map[string]float64{
			codecAV1:  codecEfficiencyAV1,
			"hevc":    codecEfficiencyH265,
			codecH265: codecEfficiencyH265,
			codecVP9:  codecEfficiencyVP9,
			"avc":     codecEfficiencyH264,
			codecH264: codecEfficiencyH264,
		},
		ResolutionBitrates: map[string]float64{
			"4k":    bitrateMbps4k,
			"1080p": bitrateMbps1080p,
			"720p":  bitrateMbps720p,
			"480p":  bitrateMbps480p,
		},
	}
)

type HeuristicVideoCategorizer struct {
	bitrateConfig BitrateConfig
}

func NewHeuristicVideoCategorizer(config *BitrateConfig) (*HeuristicVideoCategorizer, error) {
	c := cmp.Or(config, DefaultBitrateConfig)

	if err := ValidateBitrateConfig(c); err != nil {
		return nil, err
	}

	return &HeuristicVideoCategorizer{
		bitrateConfig: BitrateConfig{
			CodecEfficiency:    normalizeCodecEfficiency(c.CodecEfficiency),
			ResolutionBitrates: maps.Clone(c.ResolutionBitrates),
		},
	}, nil
}

type BitrateConfig struct {
	// Codec efficiency relative to H.264 (1.0 = baseline)
	CodecEfficiency map[string]float64

	// Expected bitrates in Mbps for H.264 at different resolutions
	ResolutionBitrates map[string]float64
}

func normalizeCodec(c string) string {
	c = strings.ToLower(c)

	switch c {
	case codecH264, "avc":
		return codecH264
	case codecH265, "hevc":
		return codecH265
	case codecVP9:
		return codecVP9
	case codecAV1:
		return codecAV1
	default:
		return c
	}
}

func ValidateBitrateConfig(cfg *BitrateConfig) error {
	if cfg == nil {
		return errors.New("config is nil")
	}

	for _, r := range requiredResolutions {
		if _, ok := cfg.ResolutionBitrates[r]; !ok {
			return fmt.Errorf("missing resolution bitrate: %s", r)
		}
	}

	if !(cfg.ResolutionBitrates["4k"] > cfg.ResolutionBitrates["1080p"] &&
		cfg.ResolutionBitrates["1080p"] > cfg.ResolutionBitrates["720p"] &&
		cfg.ResolutionBitrates["720p"] > cfg.ResolutionBitrates["480p"]) {
		return errors.New("resolution order must be: 4k > 1080p > 720p > 480p")
	}

	if cfg.CodecEfficiency == nil {
		return errors.New("CodecEfficiency missing")
	}

	normalized := normalizeCodecEfficiency(cfg.CodecEfficiency)

	for _, c := range requiredCodecs {
		if _, ok := normalized[c]; !ok {
			return fmt.Errorf("missing codec efficiency: %s", c)
		}
	}

	// ordering: h264 > vp9 > h265 > av1
	if !(normalized[codecH264] > normalized[codecVP9] &&
		normalized[codecVP9] > normalized[codecH265] &&
		normalized[codecH265] > normalized[codecAV1]) {
		return errors.New("codec efficiency must be: h264/avc > vp9 > h265/hevc > av1")
	}

	return nil
}

// normalizeCodecEfficiency returns a copy of the efficiencies keyed by normalized codec names, e.g. "hevc" -> "h265".
func normalizeCodecEfficiency(efficiency map[string]float64) map[string]float64 {
	normalized := make(map[string]float64, len(efficiency))
	for k, v := range efficiency {
		normalized[normalizeCodec(k)] = v
	}
	return normalized
}

func (c *HeuristicVideoCategorizer) GuessVideoType(video string) (model.MediaType, error) {
	videoSizeBytes, err := getFileSize(video)
	if err != nil {
		return model.MediaTypeVideos, err
	}
	info := ParseMediaInfo(video)
	return c.guessByFileMetadataAndSize(videoSizeBytes, info), nil
}

func (c *HeuristicVideoCategorizer) guessByFileMetadataAndSize(
	fileSizeBytes int64,
	info model.VideoMetadata,
) model.MediaType {
	var expectedBytesPerSecond float64

	// Try to use actual bitrate if available
	if info.Bitrate != "" {
		bitrateMbps := parseBitrate(info.Bitrate)
		if bitrateMbps > 0 {
			expectedBytesPerSecond = (bitrateMbps * bitsPerMegabit) / bitsPerByte
		}
	}

	// Fall back to estimation if bitrate not available or invalid
	if expectedBytesPerSecond == 0 {
		expectedBytesPerSecond = c.estimateBytesPerSecond(info)
	}

	// Estimate duration based on file size and bitrate
	estimatedDurationSeconds := float64(fileSizeBytes) / expectedBytesPerSecond

	if estimatedDurationSeconds >= moveDurationGuessedThresholdSeconds {
		return model.MediaTypeMovies
	}
	return model.MediaTypeVideos
}

func (c *HeuristicVideoCategorizer) estimateBytesPerSecond(info model.VideoMetadata) float64 {
	resolutionHeight := parseResolution(info.Resolution)

	codecHeuristic := c.bitrateConfig

	// Get codec efficiency, default to 1.0 if unknown
	codecEfficiency := 1.0
	// keys are normalized by NewHeuristicVideoCategorizer, e.g. "hevc" -> "h265"
	if efficiency, ok := codecHeuristic.CodecEfficiency[normalizeCodec(info.Codec)]; ok {
		codecEfficiency = efficiency
	}

	// Determine expected bitrate based on resolution
	var expectedMovieBitrate float64
	switch {
	case resolutionHeight >= resolutionHeight4k: // 4K
		expectedMovieBitrate = codecHeuristic.ResolutionBitrates["4k"] * codecEfficiency
	case resolutionHeight >= resolutionHeight1080p: // 1080p
		expectedMovieBitrate = codecHeuristic.ResolutionBitrates["1080p"] * codecEfficiency
	case resolutionHeight >= resolutionHeight720p: // 720p
		expectedMovieBitrate = codecHeuristic.ResolutionBitrates["720p"] * codecEfficiency
	default: // 480p and below
		expectedMovieBitrate = codecHeuristic.ResolutionBitrates["480p"] * codecEfficiency
	}

	return (expectedMovieBitrate * bitsPerMegabit) / bitsPerByte
}

// parseBitrate extracts bitrate in Mbps from strings like "10mbps", "5.5Mbps", "2500kbps".
func parseBitrate(bitrate string) float64 {
	bitrate = strings.ToLower(strings.TrimSpace(bitrate))

	// Remove "bps" suffix
	bitrate = strings.TrimSuffix(bitrate, "bps")

	var value float64
	multiplier := 1.0

	// Check for unit prefix
	switch {
	case strings.HasSuffix(bitrate, "k"):
		multiplier = kbpsToMbps
		bitrate = strings.TrimSuffix(bitrate, "k")
	case strings.HasSuffix(bitrate, "m"):
		multiplier = mbpsToMbps // Already in Mbps
		bitrate = strings.TrimSuffix(bitrate, "m")
	case strings.HasSuffix(bitrate, "g"):
		multiplier = gbpsToMbps
		bitrate = strings.TrimSuffix(bitrate, "g")
	default:
		// no unit prefix, assume Mbps
	}

	// Parse the numeric value
	var err error
	value, err = strconv.ParseFloat(bitrate, 64)
	if err != nil {
		return 0
	}

	return value * multiplier
}

// parseResolution extracts the numeric height from resolution strings.
func parseResolution(resolution string) int {
	resolution = strings.ToLower(strings.TrimSpace(resolution))
	resolution = strings.TrimSuffix(resolution, "p")

	// Common resolution mappings
	switch resolution {
	case "4k", "uhd":
		return resolutionHeight4k
	case "2k":
		return resolutionHeight2k
	case "fhd":
		return resolutionHeight1080p
	case "hd":
		return resolutionHeight720p
	case "sd":
		return resolutionHeight480p
	default:
		// Try to parse numeric value
		var height int
		if _, err := fmt.Sscanf(resolution, "%d", &height); err != nil {
			return defaultResolutionHeight
		}
		return height
	}
}

func getFileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}

	return info.Size(), nil
}

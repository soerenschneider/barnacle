package media

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/model"
)

var defaultMovieDurationThresholdSeconds = 3600

type VideocategorizerFfprobe struct{}

type ffprobeFormat struct {
	Duration string `json:"duration"`
}

type ffprobeOutput struct {
	Format ffprobeFormat `json:"format"`
}

func NewVideocategorizerFfprobe() (*VideocategorizerFfprobe, error) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return nil, model.ErrFfprobeNotInstalled
	}

	return &VideocategorizerFfprobe{}, nil
}

func (c *VideocategorizerFfprobe) GuessVideoType(video string) (model.MediaType, error) {
	duration, err := c.getVideoDuration(video)
	if err != nil {
		return model.MediaTypeVideos, err
	}

	log.Info().Int("duration-seconds", int(duration)).Str("file", video).Msg("Probed video duration using ffprobe")
	if int(duration) >= defaultMovieDurationThresholdSeconds {
		log.Info().Str("file", video).
			Msgf("Passed threshold of %d seconds, assuming movie", defaultMovieDurationThresholdSeconds)
		return model.MediaTypeMovies, nil
	}

	log.Warn().Str("file", video).
		Msgf("Failed threshold of %d seconds, assuming short video", defaultMovieDurationThresholdSeconds)
	return model.MediaTypeVideos, nil
}

func (c *VideocategorizerFfprobe) getVideoDuration(path string) (float64, error) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return 0, model.ErrFfprobeNotInstalled
	}

	//nolint:gosec // G204: ffprobe is a fixed binary; path is a media file passed as a single argument, not via a shell
	// no caller context available through the Videocategorizer interface, so the command is not cancellable
	cmd := exec.CommandContext(
		context.Background(),
		"ffprobe",
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		path,
	)

	out, err := cmd.Output()
	if err != nil {
		return 0, err
	}

	var result ffprobeOutput
	if err = json.Unmarshal(out, &result); err != nil {
		return 0, err
	}

	duration, err := strconv.ParseFloat(result.Format.Duration, 64)
	if err != nil {
		return 0, err
	}

	return duration, nil
}

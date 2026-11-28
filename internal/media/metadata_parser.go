package media

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/itsrenoria/ptt-go"

	"github.com/soerenschneider/barnacle/internal/model"
)

func ParseMediaInfo(filename string) model.VideoMetadata {
	parsed := ptt.Parse(filepath.Base(filename))

	ret := model.VideoMetadata{
		Title:      parsed.Title,
		Year:       parsed.Year,
		Quality:    parsed.Quality,
		Resolution: parsed.Resolution,
		Codec:      parsed.Codec,
		Bitrate:    parsed.Bitrate,
		Sample:     slices.Contains(parsed.Extras, "Sample") || isSampleDir(filepath.Dir(filename)),
	}

	if len(parsed.Episodes) > 0 {
		ret.Episode = parsed.Episodes[0]
	}

	if len(parsed.Seasons) > 0 {
		ret.Season = parsed.Seasons[0]
	}

	return ret
}

// isSampleDir returns true for directories that, by scene convention, contain samples of a release.
func isSampleDir(dir string) bool {
	name := strings.ToLower(filepath.Base(dir))
	return name == "sample" || name == "samples"
}

package media

import (
	"context"
	"testing"

	"github.com/soerenschneider/barnacle/internal/model"
)

func TestParseMediaInfo_Sample(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/loot/Release/sample.mkv", true},
		{"/loot/Release/grp-movie.title.2019.1080p-sample.mkv", true},
		{"/loot/Release/Movie.Title.2019.1080p.BluRay.x264-GRP.sample.mkv", true},
		{"/loot/Release/Movie.Title.2019.1080p.BluRay.x264-GRP-Sample.mkv", true},
		{"/loot/Release/Show.S01E01.720p.WEB.x264-GRP.sample.mkv", true},
		{"/loot/Release/Sample/grp-movietitle-1080p.mkv", true},
		{"/loot/Release/samples/grp-movietitle-1080p.mkv", true},
		// movies with "sample" in their title
		{"/loot/Sample.2021.1080p.WEB.mkv", false},
		{"/loot/The.Sample.2023.1080p.mkv", false},
		{"/loot/Release/Movie.Title.2019.1080p.BluRay.x264-GRP.mkv", false},
		// only the immediate parent directory counts
		{"/loot/Sample.Movie.Collection/Movie.Title.2019.1080p.mkv", false},
	}
	for _, tt := range tests {
		if got := ParseMediaInfo(tt.path).Sample; got != tt.want {
			t.Errorf("ParseMediaInfo(%q).Sample = %v, want %v", tt.path, got, tt.want)
		}
	}
}

type countingApi struct {
	calls int
}

func (c *countingApi) Search(_ context.Context, _ model.VideoMetadata) ([]model.ExternalApiResponse, error) {
	c.calls++
	return nil, model.ErrNotFound
}

func TestMediaCategorizer_SamplesSkipExternalApis(t *testing.T) {
	heuristic, err := NewHeuristicVideoCategorizer(nil)
	if err != nil {
		t.Fatal(err)
	}
	api := &countingApi{}
	c := &MediaCategorizer{
		heuristicCategorizer: heuristic,
		externalApis:         map[string]ExternalApi{"counting": api},
		categorizationOrder:  []string{categorizationOrderExternalApi, categorizationOrderHeuristic},
	}

	mt, _ := c.detectVideoType(context.Background(), "/loot/Release/Movie.Title.2019.1080p.BluRay.x264-GRP.sample.mkv")
	if mt != model.MediaTypeVideos {
		t.Errorf("expected sample to be categorized as %s, got %s", model.MediaTypeVideos, mt)
	}
	if api.calls != 0 {
		t.Errorf("expected no external API calls for samples, got %d", api.calls)
	}

	c.detectVideoType(context.Background(), "/loot/Release/Movie.Title.2019.1080p.BluRay.x264-GRP.mkv")
	if api.calls != 1 {
		t.Errorf("expected main video to be looked up once, got %d", api.calls)
	}
}

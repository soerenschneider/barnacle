package media

import (
	"context"
	"testing"

	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/model"
)

func TestAdultDetector_Check(t *testing.T) {
	detector := NewAdultDetector(nil, nil)

	notFlagged := []string{
		"Analyze.This.1999.1080p.BluRay.x264-GROUP.mkv",
		"Pussycat.Dolls.Live.mkv",
		"Assassins.Creed.2016.1080p.mkv",
		"Cockpit.2017.WEB.mkv",
		"Sussex.Detectives.S01E01.mkv",
		"Great.Expectations.Dickens.2011.mkv",
		"Hancock.2008.1080p.mkv",
		"Scunthorpe.United.2024.mkv",
		"Sex.and.the.City.S01E01.mkv",
		"Masters.of.Sex.S01E01.mkv",
		"Nymphomaniac.Vol.I.2013.mkv",
		"xXx.2002.1080p.BluRay.mkv",
		// weak keywords alone are not sufficient
		"Motherless.Brooklyn.2019.1080p.mkv",
		"Threesome.1994.1080p.mkv",
		"The.Playboy.Club.S01E01.mkv",
		"Sex.Tape.2014.1080p.mkv",
		"Wife.Swap.S01E01.mkv",
		"The.Blue.Angel.1930.mkv",
	}
	for _, name := range notFlagged {
		if v := detector.Check(name); v.IsSufficient() {
			t.Errorf("%s: expected not to be flagged, got %+v", name, v)
		}
	}

	flagged := []string{
		"Some.Studio.21.10.05.Jane.Doe.XXX.1080p.MP4-GROUP.mp4",
		"Brazzers.21.01.01.Some.Scene.1080p.mp4",
		"RealityKings.21.01.01.Some.Scene.1080p.mp4",
		"BangBros.Scene.1080p.mp4",
		"MYLF.Jane.Doe.1080p.mp4",
		"Amateur.Gangbang.Party.720p.mp4",
		// joined multi-token keyword
		"AmateurGangbang.Compilation.1080p.mp4",
		// weak keyword plus date pattern
		"Studio.21.01.01.Jane.Doe.Anal.720p.mp4",
		// two weak keywords
		"Lisa.Ann.Threesome.720p.mp4",
	}
	for _, name := range flagged {
		if v := detector.Check(name); !v.IsSufficient() {
			t.Errorf("%s: expected to be flagged, got %+v", name, v)
		}
	}
}

func TestAdultDetector_Tag(t *testing.T) {
	detector := NewAdultDetector(nil, nil)
	if !detector.Check("Some.Release.XXX.1080p").Tagged {
		t.Error("expected upper case XXX to be detected as tag")
	}
	if detector.Check("xXx.2002.1080p").Tagged {
		t.Error("expected xXx not to be detected as tag")
	}
}

func TestAdultDetector_ReleaseDirName(t *testing.T) {
	detector := NewAdultDetector(nil, nil)
	if !detector.Check("scene.mp4", "Some.Studio.21.10.05.Jane.Doe.XXX.1080p").Tagged {
		t.Error("expected tag in directory name to be detected")
	}
}

func TestAdultDetector_UserKeywords(t *testing.T) {
	detector := NewAdultDetector([]string{"My Studio", "motherless"}, []string{"brazzers"})

	if !detector.Check("My.Studio.Scene.1080p.mp4").IsSufficient() {
		t.Error("expected additional keyword to be sufficient")
	}
	if !detector.Check("Motherless.Clip.mp4").IsSufficient() {
		t.Error("expected additional keyword to override weak built-in keyword")
	}
	if detector.Check("Brazzers.Scene.1080p.mp4").IsCandidate() {
		t.Error("expected ignored keyword not to match")
	}
}

type fakeApi struct {
	response []model.ExternalApiResponse
}

func (f *fakeApi) Search(_ context.Context, _ model.VideoMetadata) ([]model.ExternalApiResponse, error) {
	return f.response, nil
}

func TestMediaCategorizer_ExternalMatchVetoesKeywords(t *testing.T) {
	heuristic, err := NewHeuristicVideoCategorizer(nil)
	if err != nil {
		t.Fatal(err)
	}

	newCategorizer := func(api ExternalApi) *MediaCategorizer {
		c := &MediaCategorizer{
			heuristicCategorizer: heuristic,
			config:               &config.Config{AdultContent: config.AdultContentTrash},
			adultDetector:        NewAdultDetector([]string{"brooklyn"}, nil),
			categorizationOrder:  []string{categorizationOrderExternalApi, categorizationOrderHeuristic},
		}
		if api != nil {
			c.externalApis = map[string]ExternalApi{"fake": api}
		}
		return c
	}

	file := "/loot/Motherless.Brooklyn.2019.1080p.BluRay.mkv"

	matched := newCategorizer(&fakeApi{response: []model.ExternalApiResponse{
		{Name: "Motherless Brooklyn", Year: 2019, Type: model.MediaTypeMovies, Metadata: model.ExternalApiMetadata{Provider: "fake"}},
	}})
	if mt, _ := matched.detectVideoType(context.Background(), file); mt != model.MediaTypeMovies {
		t.Errorf("expected identified movie to be kept, got %s", mt)
	}

	unmatched := newCategorizer(&fakeApi{})
	if mt, _ := unmatched.detectVideoType(context.Background(), file); mt != model.MediaTypeFiltered {
		t.Errorf("expected unidentified video to be filtered, got %s", mt)
	}

	tagged := newCategorizer(&fakeApi{response: []model.ExternalApiResponse{
		{Name: "Motherless Brooklyn", Year: 2019, Type: model.MediaTypeMovies, Metadata: model.ExternalApiMetadata{Provider: "fake"}},
	}})
	if mt, _ := tagged.detectVideoType(context.Background(), "/loot/Motherless.Brooklyn.2019.XXX.1080p.mkv"); mt != model.MediaTypeFiltered {
		t.Errorf("expected tagged video to be filtered regardless of external match, got %s", mt)
	}
}

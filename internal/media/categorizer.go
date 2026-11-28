// Package media detects media types, parses release names and matches related files such as subtitles.
package media

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/rs/zerolog/log"
	"go.uber.org/multierr"

	"github.com/soerenschneider/barnacle/internal/api"
	"github.com/soerenschneider/barnacle/internal/config"
	"github.com/soerenschneider/barnacle/internal/model"
)

var ExtensionMap = map[string]model.MediaType{
	// videos
	".mp4":  model.MediaTypeVideos,
	".mkv":  model.MediaTypeVideos,
	".avi":  model.MediaTypeVideos,
	".mov":  model.MediaTypeVideos,
	".wmv":  model.MediaTypeVideos,
	".flv":  model.MediaTypeVideos,
	".webm": model.MediaTypeVideos,

	// subtitles
	".srt": model.MediaTypeSubtitles,
	".ass": model.MediaTypeSubtitles,
	".ssa": model.MediaTypeSubtitles,
	".sub": model.MediaTypeSubtitles,

	// music
	".mp3":  model.MediaTypeMusic,
	".flac": model.MediaTypeMusic,
	".aac":  model.MediaTypeMusic,
	".wav":  model.MediaTypeMusic,
	".ogg":  model.MediaTypeMusic,
	".m4a":  model.MediaTypeMusic,

	// images
	".jpg":  model.MediaTypeImages,
	".jpeg": model.MediaTypeImages,
	".png":  model.MediaTypeImages,
	".gif":  model.MediaTypeImages,
	".bmp":  model.MediaTypeImages,
	".webp": model.MediaTypeImages,
	".tiff": model.MediaTypeImages,

	// ebooks
	".epub": model.MediaTypeEbooks,
	".mobi": model.MediaTypeEbooks,
	".pdf":  model.MediaTypeEbooks,
	".azw":  model.MediaTypeEbooks,
}

const (
	categorizationOrderRuntime     = "runtime"
	categorizationOrderHeuristic   = "heuristic"
	categorizationOrderExternalApi = "external-api"
)

type Videocategorizer interface {
	GuessVideoType(video string) (model.MediaType, error)
}

type ExternalApi interface {
	Search(ctx context.Context, metadata model.VideoMetadata) ([]model.ExternalApiResponse, error)
}

type MediaCategorizer struct {
	runtimeCategorizer   Videocategorizer
	heuristicCategorizer Videocategorizer

	externalApis        map[string]ExternalApi
	categorizationOrder []string
	config              *config.Config

	// adultDetector is nil if adult content should be kept
	adultDetector *AdultDetector
}

func NewMediaCategorizer(cfg *config.Config) (*MediaCategorizer, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}

	heuristicCategorizer, err := NewHeuristicVideoCategorizer(nil)
	if err != nil {
		return nil, err
	}

	ret := &MediaCategorizer{
		heuristicCategorizer: heuristicCategorizer,
		config:               cfg,
	}

	// Only set if available: a typed nil pointer would not be nil as Videocategorizer and fail for every video.
	if ffprober, ffprobeErr := NewVideocategorizerFfprobe(); ffprobeErr != nil {
		log.Warn().Err(ffprobeErr).Msg("ffprobe not available, falling back to guessing video type based on heuristics")
	} else {
		ret.runtimeCategorizer = ffprober
	}

	if cfg.OmdbApiKey != "" || cfg.TvdbApiKey != "" {
		ret.externalApis, err = buildClients(cfg)
		if err != nil {
			return nil, err
		}
	}

	if cfg.FilterAdultContent() {
		ret.adultDetector = NewAdultDetector(cfg.AdultKeywords, cfg.AdultKeywordsIgnore)
	}

	ret.categorizationOrder = []string{
		categorizationOrderExternalApi,
		categorizationOrderRuntime,
		categorizationOrderHeuristic,
	}

	return ret, nil
}

func buildClients(c *config.Config) (map[string]ExternalApi, error) {
	clients := make(map[string]ExternalApi)

	httpClient := retryablehttp.NewClient().HTTPClient

	if c.OmdbApiKey != "" {
		client, err := api.NewOmdbClient(c.OmdbApiKey, httpClient)
		if err != nil {
			return nil, err
		}
		clients["omdb"] = client
	}

	if c.TvdbApiKey != "" {
		client, err := api.NewTvdbClient(c.TvdbApiKey, "", c.TvdbApiTokenFile, httpClient)
		if err != nil {
			return nil, err
		}
		clients["tvdb"] = client
	}

	if c.CacheExternalApis {
		for name, client := range clients {
			cached, err := api.NewCachedProvider(client)
			if err != nil {
				return nil, err
			}
			clients[name] = cached
		}
	}

	return clients, nil
}

func (c *MediaCategorizer) DetectMediaInfo(ctx context.Context, path string) (model.MediaType, model.MediaMetadata) {
	ext := strings.ToLower(filepath.Ext(path))
	if mt, ok := ExtensionMap[ext]; ok {
		if mt == model.MediaTypeVideos {
			return c.detectVideoType(ctx, path)
		}
		return mt, model.MediaMetadata{}
	}
	return model.MediaTypeUnknown, model.MediaMetadata{}
}

func (c *MediaCategorizer) detectVideoType(
	ctx context.Context,
	filename string,
) (model.MediaType, model.MediaMetadata) {
	if c.adultDetector == nil {
		mt, metadata, _ := c.classifyVideo(ctx, filename)
		return mt, metadata
	}

	// the release name is often only part of the directory name, the files within are named arbitrarily
	verdict := c.adultDetector.Check(filepath.Base(filename), filepath.Base(filepath.Dir(filename)))
	if verdict.Tagged {
		// no need to waste external API calls
		log.Info().Str("path", filename).Msg("Content filter matched")
		return model.MediaTypeFiltered, model.MediaMetadata{}
	}

	mt, metadata, identified := c.classifyVideo(ctx, filename)
	if !verdict.IsCandidate() {
		return mt, metadata
	}

	if identified {
		log.Debug().Str("path", filename).Strs("keywords", verdict.Keywords()).
			Msg("Content filter matched, but video was identified as regular movie or show")
		return mt, metadata
	}

	if !verdict.IsSufficient() {
		log.Debug().Str("path", filename).Strs("keywords", verdict.Keywords()).
			Msg("Content filter matched weak keywords only, ignoring")
		return mt, metadata
	}

	log.Info().Str("path", filename).Msg("Content filter matched")
	log.Debug().Str("path", filename).Strs("keywords", verdict.Keywords()).Bool("date", verdict.DatePattern).
		Msg("Content filter details")
	return model.MediaTypeFiltered, metadata
}

// classifyVideo determines the type of video. The returned bool is true if the video could be identified as a known
// movie or show, either by an external API or by its episode numbering.
func (c *MediaCategorizer) classifyVideo(
	ctx context.Context,
	filename string,
) (model.MediaType, model.MediaMetadata, bool) {
	videoMetadata := ParseMediaInfo(filename)
	metadata := model.MediaMetadata{
		Video: &videoMetadata,
	}

	// Samples are never kept, no need to spend external API calls or run ffprobe on them
	if videoMetadata.Sample {
		log.Debug().Str("path", filename).Msg("Detected sample")
		return model.MediaTypeVideos, metadata, false
	}

	for _, step := range c.categorizationOrder {
		var categorizer Videocategorizer
		var name string

		switch step {
		case categorizationOrderExternalApi:
			if mt, ok := c.classifyByExternalApis(ctx, filename, metadata); ok {
				return mt, metadata, true
			}
			continue
		case categorizationOrderRuntime:
			categorizer, name = c.runtimeCategorizer, "ffprobe"
		case categorizationOrderHeuristic:
			categorizer, name = c.heuristicCategorizer, "heuristic"
		default:
			continue
		}

		// we need to perform this check on each conditional as the order is not fixed and the categorizer is based
		// on the assumption that we already filtered out tv shows
		if metadata.Video.IsTvShow() {
			return model.MediaTypeShows, metadata, true
		}

		if categorizer == nil {
			continue
		}

		if vt, ok := guessVideoType(categorizer, name, filename); ok {
			return vt, metadata, false
		}
	}

	return model.MediaTypeVideos, metadata, false
}

// classifyByExternalApis tries to identify the video using the external APIs. On success, the external data is
// merged into metadata and the returned bool is true.
func (c *MediaCategorizer) classifyByExternalApis(
	ctx context.Context,
	filename string,
	metadata model.MediaMetadata,
) (model.MediaType, bool) {
	// If we detected that the file is an episode of a TV show, we can save some API calls quota because we already
	// successfully determined the type of the file. However, if we do
	// - not need to preserve calls and
	// - the year of the metadata is missing
	// we can still perform API calls to external providers to enrich metadata.
	if metadata.Video.IsTvShow() && metadata.Video.Year == 0 && c.config.PreserveApiCalls {
		return model.MediaTypeShows, true
	}

	if len(c.externalApis) == 0 {
		return "", false
	}

	best, err := c.queryExternalApis(ctx, *metadata.Video, nil)
	// errors to this function may not be fatal
	if err != nil {
		if errors.Is(err, model.ErrNoMatch) {
			log.Warn().Err(err).Str("categorizer", "external-api").Str("path", filename).
				Msg("no good match found for video")
		} else {
			log.Err(err).Str("categorizer", "external-api").Str("path", filename).
				Msg("could not query external api(s)")
		}
	}

	if best == nil {
		return "", false
	}

	metadata.Video.MergeExternalData(*best)
	log.Info().Str("categorizer", "external-api").Str("provider", best.Metadata.Provider).Str("path", filename).
		Str("type", string(best.Type)).Msg("detected video type")
	return best.Type, true
}

// guessVideoType runs the given categorizer and logs the outcome. The returned bool is false if the categorizer failed.
func guessVideoType(categorizer Videocategorizer, name, filename string) (model.MediaType, bool) {
	vt, err := categorizer.GuessVideoType(filename)
	if err != nil {
		log.Err(err).Str("categorizer", name).Str("path", filename).Msg("could not guess video type")
		return "", false
	}

	log.Info().Str("categorizer", name).Str("path", filename).Str("type", string(vt)).Msg("detected video type")
	return vt, true
}

// queryExternalApis fans out to multiple providers and merges results.
// If some providers fail, it may return both a valid response and a non-nil
// error containing the provider failures. Callers should check whether the
// returned response is non-nil before treating the error as fatal.
func (c *MediaCategorizer) queryExternalApis(
	ctx context.Context,
	metadata model.VideoMetadata,
	_ *int,
) (*model.ExternalApiResponse, error) {
	results := make(map[string][]model.ExternalApiResponse)
	var errs error
	mutex := &sync.Mutex{}
	wg := &sync.WaitGroup{}

	for provider, client := range c.externalApis {
		wg.Go(func() {
			res, err := client.Search(ctx, metadata)
			mutex.Lock()
			defer mutex.Unlock()
			if err != nil {
				errs = multierr.Append(errs, fmt.Errorf("error querying %s: %w", provider, err))
			} else {
				results[provider] = res
			}
		})
	}

	wg.Wait()

	best, err := matchExternalApiResponse(metadata, results)
	if err != nil {
		return nil, multierr.Append(errs, err)
	}

	return &best, errs
}

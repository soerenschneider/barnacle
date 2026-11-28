// Package api contains clients for the external metadata providers (OMDb, TVDB) that are used to identify media,
// and a caching wrapper around them.
package api

import (
	"context"
	"errors"
	"sync"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/model"
)

type api interface {
	Search(ctx context.Context, metadata model.VideoMetadata) ([]model.ExternalApiResponse, error)
}

type CachedProvider struct {
	provider api

	mutex         sync.Mutex
	cachedResults map[model.VideoMetadata][]model.ExternalApiResponse
}

func NewCachedProvider(provider api) (*CachedProvider, error) {
	if provider == nil {
		return nil, errors.New("provider is nil")
	}

	return &CachedProvider{
		provider:      provider,
		cachedResults: make(map[model.VideoMetadata][]model.ExternalApiResponse),
	}, nil
}

func (p *CachedProvider) Search(
	ctx context.Context,
	metadata model.VideoMetadata,
) ([]model.ExternalApiResponse, error) {
	p.mutex.Lock()
	results, found := p.cachedResults[metadata]
	p.mutex.Unlock()
	if found {
		log.Debug().Str("provider", "cache").Str("title", metadata.Title).Msg("serving results from cache")
		return results, nil
	}

	result, err := p.provider.Search(ctx, metadata)
	if err != nil {
		return nil, err
	}

	// not locked during the search, so a slow provider does not block lookups of other titles
	p.mutex.Lock()
	p.cachedResults[metadata] = result
	p.mutex.Unlock()
	return result, nil
}

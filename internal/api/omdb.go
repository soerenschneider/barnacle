package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/model"
)

var defaultBaseUrl = "https://www.omdbapi.com/"

const omdbRequestTimeout = 10 * time.Second

type OmdbClient struct {
	apiKey string
	base   string

	client *http.Client
}

func NewOmdbClient(apiKey string, client *http.Client) (*OmdbClient, error) {
	ret := &OmdbClient{
		apiKey: apiKey,
		base:   "https://www.omdbapi.com/",
		client: http.DefaultClient,
	}

	if client != nil {
		ret.client = client
	}

	return ret, nil
}

type OMDBSearchResponse struct {
	Search       []OMDBSearchItem `json:"Search"`
	TotalResults string           `json:"totalResults"`
	Response     string           `json:"Response"`
}

type OMDBSearchItem struct {
	Title  string `json:"Title"`
	Year   string `json:"Year"`
	ImdbID string `json:"imdbID"`
	Type   string `json:"Type"`
	Poster string `json:"Poster"`
}

func (c *OmdbClient) Search(ctx context.Context, metadata model.VideoMetadata) ([]model.ExternalApiResponse, error) {
	searchParams := asSearchParam(metadata)
	start := time.Now()
	resp, err := c.performSearch(ctx, searchParams)
	if err != nil {
		return nil, err
	}

	timeTaken := time.Since(start)

	if resp == nil || resp.Response == "False" || len(resp.Search) == 0 {
		log.Info().Str("provider", "omdb").Int64("dur", timeTaken.Milliseconds()).
			Str("query", searchParams.String()).Msg("No results found")
		return nil, fmt.Errorf("searching for %s: %w", metadata.Title, model.ErrNotFound)
	}

	log.Info().Str("provider", "omdb").Int64("dur", timeTaken.Milliseconds()).Int("results", len(resp.Search)).
		Str("query", searchParams.String()).Msg("Found results")
	return mapResponse(*resp), nil
}

func mapResponse(resp OMDBSearchResponse) []model.ExternalApiResponse {
	responses := make([]model.ExternalApiResponse, 0, len(resp.Search))

	for _, item := range resp.Search {
		ret := model.ExternalApiResponse{
			Name:     item.Title,
			Metadata: model.ExternalApiMetadata{},
		}

		year, err := strconv.Atoi(item.Year)
		if err == nil && year > 0 {
			ret.Year = year
		}

		switch strings.ToLower(item.Type) {
		case searchTypeMovie:
			ret.Type = model.MediaTypeMovies
		case searchTypeSeries:
			ret.Type = model.MediaTypeShows
		default:
			ret.Type = model.MediaTypeVideos
		}

		ret.Metadata = model.ExternalApiMetadata{
			Provider: "omdb",
			Id:       item.ImdbID,
		}

		responses = append(responses, ret)
	}

	return responses
}

func (c *OmdbClient) performSearch(ctx context.Context, searchParams SearchParams) (*OMDBSearchResponse, error) {
	params := url.Values{}
	params.Add("apikey", c.apiKey)
	params.Add("s", searchParams.Query)
	if searchParams.Type != "" {
		params.Add("type", searchParams.Type)
	}
	if searchParams.Year != nil {
		params.Add("y", strconv.Itoa(*searchParams.Year))
	}

	ctx, cancel := context.WithTimeout(ctx, omdbRequestTimeout)
	defer cancel()

	searchURL := cmp.Or(c.base, defaultBaseUrl) + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL, http.NoBody)
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	// Check response status
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, model.ErrAuthFailed
	}
	if resp.StatusCode == http.StatusBadRequest {
		return nil, errors.New("bad request")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var result *OMDBSearchResponse
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if err = json.Unmarshal(data, &result); err != nil {
		return nil, err
	}

	return result, nil
}

package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/model"
)

// errTokenRefreshed signals that the request was rejected with 401 and is worth retrying with the refreshed token.
var errTokenRefreshed = errors.New("api token refreshed")

const (
	defaultTvDbResultsLimit = 3
	defaultTvdbBaseUrl      = "https://api4.thetvdb.com/v4"

	// Entity types used by both the OMDb and the TVDB API.
	searchTypeMovie  = "movie"
	searchTypeSeries = "series"
)

type TvdbClient struct {
	base         string
	apiKey       string
	apiTokenFile string

	// mutex guards apiToken, which is refreshed while searches may be running.
	mutex    sync.Mutex
	apiToken string

	client *http.Client
}

func NewTvdbClient(apiKey, apiToken, apiTokenFile string, client *http.Client) (*TvdbClient, error) {
	if apiKey == "" {
		return nil, errors.New("apiKey must be set")
	}

	if apiTokenFile != "" && apiToken != "" {
		return nil, errors.New("cannot specify both apiToken and apiTokenFile")
	}

	if apiTokenFile != "" {
		token, found, err := readTokenFile(apiTokenFile)
		if err != nil {
			return nil, err
		}
		if found {
			apiToken = token
		}
	}

	ret := &TvdbClient{
		apiKey:       apiKey,
		apiToken:     apiToken,
		apiTokenFile: apiTokenFile,
		base:         defaultTvdbBaseUrl,
		client:       http.DefaultClient,
	}

	if client != nil {
		ret.client = client
	}

	return ret, nil
}

// readTokenFile reads a previously persisted API token. A missing file is not an error.
func readTokenFile(apiTokenFile string) (string, bool, error) {
	data, err := os.ReadFile(apiTokenFile) //nolint:gosec // G304: path is user-configured
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("error reading API token file: %w", err)
	}
	// a trailing newline, e.g. from an editor, would end up in the Authorization header
	return strings.TrimSpace(string(data)), true, nil
}

func (c *TvdbClient) Search(ctx context.Context, metadata model.VideoMetadata) ([]model.ExternalApiResponse, error) {
	searchParams := asSearchParam(metadata)
	start := time.Now()
	resp, err := c.performSearch(ctx, searchParams)
	if err != nil {
		return nil, err
	}
	timeTaken := time.Since(start)

	if len(resp.Data) > 0 {
		log.Info().Str("provider", "tvdb").Int64("dur", timeTaken.Milliseconds()).Int("results", len(resp.Data)).
			Str("query", searchParams.String()).Msg("Found results")
	} else {
		log.Info().Str("provider", "tvdb").Int64("dur", timeTaken.Milliseconds()).
			Str("query", searchParams.String()).Msg("No results found")
	}

	var results []model.ExternalApiResponse
	for i := range resp.Data {
		results = append(results, convertTvdbSearchResult(resp.Data[i]))
	}

	return results, nil
}

func asSearchParam(metadata model.VideoMetadata) SearchParams {
	ret := SearchParams{
		Query: metadata.Title,
	}

	if metadata.IsTvShow() {
		ret.Type = searchTypeSeries
	} else {
		ret.Type = searchTypeMovie
	}

	if metadata.Year != 0 {
		ret.Year = &metadata.Year
	}

	return ret
}

func convertTvdbSearchResult(r SearchResult) model.ExternalApiResponse {
	ret := model.ExternalApiResponse{
		Name: r.Name,
		Metadata: model.ExternalApiMetadata{
			Provider: "tvdb",
			Id:       r.ID,
		},
	}

	switch r.Type {
	case searchTypeMovie:
		ret.Type = model.MediaTypeMovies
	case searchTypeSeries:
		ret.Type = model.MediaTypeShows
	default:
		// other entity types (person, company) leave the media type unset
	}

	if r.Year != "" {
		year, err := strconv.Atoi(r.Year)
		if err == nil {
			ret.Year = year
		}
	}

	return ret
}

type LoginRequest struct {
	APIKey string `json:"apikey"`
	Pin    string `json:"pin,omitempty"`
}

// LoginData contains the token data from login response.
type LoginData struct {
	Token string `json:"token"`
}

// LoginResponse represents the login API response.
type LoginResponse struct {
	Data   LoginData `json:"data"`
	Status string    `json:"status"`
}

// Login authenticates with the API and returns an auth token
// The token has one month validation length.
func (c *TvdbClient) Login(ctx context.Context) (string, error) {
	// Build the login URL
	loginURL := cmp.Or(c.base, defaultTvdbBaseUrl) + "/login"

	// Create request body
	reqBody := LoginRequest{
		APIKey: c.apiKey,
	}

	// Marshal request to JSON
	jsonData, err := json.Marshal(reqBody) //nolint:gosec // G117: the API key must be sent to obtain a token
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create the HTTP request
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Add("Content-Type", "application/json")
	req.Header.Add("Accept", "application/json")

	// Execute the request
	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	// Check response status
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("login failed with status code: %d", resp.StatusCode)
	}

	// Decode the response
	var loginResp LoginResponse
	if err = json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	// Check if token is present
	if loginResp.Data.Token == "" {
		return "", errors.New("no token received in response")
	}

	return loginResp.Data.Token, nil
}

func (c *TvdbClient) authorize(ctx context.Context) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	token, err := c.Login(ctx)
	if err != nil {
		return err
	}

	c.apiToken = token

	if token != "" && c.apiTokenFile != "" {
		if writeErr := os.WriteFile(c.apiTokenFile, []byte(token), 0o600); writeErr != nil {
			log.Error().Err(writeErr).Msg("Failed to write API token to file for future use")
		}
	}

	return nil
}

func (c *TvdbClient) token() string {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	return c.apiToken
}

// SearchResult represents a single search result.
type SearchResult struct {
	Aliases              []string `json:"aliases,omitempty"`
	Companies            []string `json:"companies,omitempty"`
	CompanyType          string   `json:"companyType,omitempty"`
	Country              string   `json:"country,omitempty"`
	Director             string   `json:"director,omitempty"`
	FirstAirTime         string   `json:"first_air_time,omitempty"`
	Genres               []string `json:"genres,omitempty"`
	ID                   string   `json:"id,omitempty"`
	ImageURL             string   `json:"image_url,omitempty"`
	Name                 string   `json:"name,omitempty"`
	IsOfficial           bool     `json:"is_official,omitempty"`
	NameTranslated       string   `json:"name_translated,omitempty"`
	Network              string   `json:"network,omitempty"`
	ObjectID             string   `json:"objectID,omitempty"`
	OfficialList         string   `json:"officialList,omitempty"`
	Overview             string   `json:"overview,omitempty"`
	OverviewTranslated   []string `json:"overview_translated,omitempty"`
	Poster               string   `json:"poster,omitempty"`
	Posters              []string `json:"posters,omitempty"`
	PrimaryLanguage      string   `json:"primary_language,omitempty"`
	Status               string   `json:"status,omitempty"`
	Slug                 string   `json:"slug,omitempty"`
	Studios              []string `json:"studios,omitempty"`
	Title                string   `json:"title,omitempty"`
	Thumbnail            string   `json:"thumbnail,omitempty"`
	TranslationsWithLang []string `json:"translationsWithLang,omitempty"`
	TvdbID               string   `json:"tvdb_id,omitempty"`
	Type                 string   `json:"type,omitempty"`
	Year                 string   `json:"year,omitempty"`
}

type Links struct {
	Prev     *string `json:"prev,omitempty"`
	Self     *string `json:"self,omitempty"`
	Next     *string `json:"next,omitempty"`
	Total    *int    `json:"total,omitempty"`
	PageSize *int    `json:"page_size,omitempty"`
}

type SearchResponse struct {
	Data   []SearchResult `json:"data"`
	Status string         `json:"status"`
	Links  *Links         `json:"links,omitempty"`
}

type SearchParams struct {
	Query  string // Primary search string
	Type   string // Entity type: movie, series, person, or company
	Year   *int   // Specific year (for series and movies)
	Offset *int   // Pagination offset
	Limit  *int   // Result limit
}

func (s SearchParams) String() string {
	var parts []string

	if s.Query != "" {
		parts = append(parts, fmt.Sprintf("query=%q", s.Query))
	}

	if s.Type != "" {
		parts = append(parts, "type="+s.Type)
	}

	if s.Year != nil {
		parts = append(parts, fmt.Sprintf("year=%d", *s.Year))
	}

	if s.Offset != nil {
		parts = append(parts, fmt.Sprintf("offset=%d", *s.Offset))
	}

	if s.Limit != nil {
		parts = append(parts, fmt.Sprintf("limit=%d", *s.Limit))
	}

	return fmt.Sprintf("SearchParams{%s}", strings.Join(parts, ","))
}

// performSearch performs a search request to the API endpoint, refreshing the API token once if it is rejected.
func (c *TvdbClient) performSearch(ctx context.Context, params SearchParams) (*SearchResponse, error) {
	searchURL, err := c.buildSearchURL(params)
	if err != nil {
		return nil, err
	}

	var resp *SearchResponse
	for range 2 {
		resp, err = c.doSearchRequest(ctx, searchURL)
		if err == nil {
			return resp, nil
		}

		// this error is permanent
		if errors.Is(err, model.ErrAuthFailed) {
			return nil, err
		}
	}

	// the last attempt was answered with 401 again although the token had just been refreshed
	if errors.Is(err, errTokenRefreshed) {
		return nil, model.ErrAuthFailed
	}
	return nil, err
}

// buildSearchURL builds the search URL with the query parameters that are set.
func (c *TvdbClient) buildSearchURL(params SearchParams) (string, error) {
	u, err := url.Parse(cmp.Or(c.base, defaultTvdbBaseUrl) + "/search")
	if err != nil {
		return "", fmt.Errorf("invalid base URL: %w", err)
	}

	q := u.Query()

	if params.Query != "" {
		q.Add("query", params.Query)
	}
	if params.Type != "" {
		q.Add("type", params.Type)
	}
	if params.Year != nil {
		q.Add("year", strconv.Itoa(*params.Year))
	}
	if params.Offset != nil {
		q.Add("offset", strconv.Itoa(*params.Offset))
	}
	if params.Limit != nil {
		q.Add("limit", strconv.Itoa(*params.Limit))
	} else {
		q.Add("limit", strconv.Itoa(defaultTvDbResultsLimit))
	}

	u.RawQuery = q.Encode()
	return u.String(), nil
}

// doSearchRequest performs a single search request. It returns errTokenRefreshed if the request was rejected with
// 401 and the API token has been refreshed successfully.
func (c *TvdbClient) doSearchRequest(ctx context.Context, searchURL string) (*SearchResponse, error) {
	// Create the HTTP request
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Add authorization header (adjust based on your API's auth method)
	if c.token() == "" {
		if authErr := c.authorize(ctx); authErr != nil {
			return nil, model.ErrAuthFailed
		}
	}

	req.Header.Add("Authorization", "Bearer "+c.token())
	req.Header.Add("Accept", "application/json")

	// Execute the request
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	// Check response status
	if resp.StatusCode == http.StatusUnauthorized {
		if authErr := c.authorize(ctx); authErr != nil {
			return nil, model.ErrAuthFailed
		}
		log.Info().Str("component", "tvdb-client").Msg("Successfully refreshed API token")
		return nil, errTokenRefreshed
	}
	if resp.StatusCode == http.StatusBadRequest {
		return nil, errors.New("bad request: max results overflow")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	// Decode the response
	var searchResp SearchResponse
	if err = json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &searchResp, nil
}

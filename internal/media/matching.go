package media

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"

	"github.com/soerenschneider/barnacle/internal/model"
)

func MatchSubtitles(dc *model.DirectoryContent) map[string]string {
	if len(dc.FilesByMediaType[model.MediaTypeSubtitles]) == 0 {
		return nil
	}

	matchingSubtitles := make(map[string]string)
	for _, subtitle := range dc.FilesByMediaType[model.MediaTypeSubtitles] {
		if video, found := findVideoForSubtitle(dc, subtitle); found {
			matchingSubtitles[subtitle] = video
			continue
		}

		subtitlesFound := len(dc.FilesByMediaType[model.MediaTypeSubtitles])
		videosFound := len(dc.FilesByMediaType[model.MediaTypeMovies]) + len(dc.FilesByMediaType[model.MediaTypeShows])
		if subtitlesFound == 1 && videosFound == subtitlesFound {
			matchingSubtitles[subtitle] = singleVideo(dc)
		}

		distinctSubtitles := amountOfMultilingualSubtitles(dc.FilesByMediaType[model.MediaTypeSubtitles])
		if videosFound == 1 && distinctSubtitles == 1 {
			matchingSubtitles[subtitle] = singleVideo(dc)
		}

		if _, matched := matchingSubtitles[subtitle]; !matched {
			log.Warn().Str("subtitle", subtitle).Msg("No match found for subtitle")
		}
	}

	return matchingSubtitles
}

// findVideoForSubtitle looks for a show or movie whose normalized name equals the normalized name of the subtitle.
func findVideoForSubtitle(dc *model.DirectoryContent, subtitle string) (string, bool) {
	var subtitleCleansed string
	langInfo := HasLanguageCodeExtension(subtitle)
	if langInfo.Valid {
		subtitleCleansed = StripLangAndExtension(subtitle)
	} else {
		subtitleCleansed = removeExtension(subtitle)
	}
	subtitleCleansed = NormalizeName(subtitleCleansed)

	// shows take precedence over movies, the first match wins
	for _, mt := range []model.MediaType{model.MediaTypeShows, model.MediaTypeMovies} {
		for _, candidate := range dc.FilesByMediaType[mt] {
			videoNameCleansed := removeExtension(candidate)
			videoNameNormalized := NormalizeName(videoNameCleansed)
			if strings.EqualFold(subtitleCleansed, videoNameNormalized) {
				log.Debug().Str("video", candidate).Str("subtitle", subtitle).Msg("Matched subtitle to video")
				return candidate, true
			}
		}
	}

	return "", false
}

// singleVideo returns the only movie if there is exactly one movie, otherwise the first show.
func singleVideo(dc *model.DirectoryContent) string {
	if len(dc.FilesByMediaType[model.MediaTypeMovies]) == 1 {
		return dc.FilesByMediaType[model.MediaTypeMovies][0]
	}
	return dc.FilesByMediaType[model.MediaTypeShows][0]
}

func AdaptSubtitleName(video, subtitle string) string {
	movieNameWithoutExt := removeExtension(video)
	langInfo := HasLanguageCodeExtension(subtitle)
	ext := filepath.Ext(subtitle)
	if ext == "" {
		if langInfo.Valid {
			return fmt.Sprintf("%s.%s.%s", movieNameWithoutExt, langInfo.LanguageCode, subtitle)
		}
		return fmt.Sprintf("%s.%s", movieNameWithoutExt, subtitle)
	}
	if langInfo.Valid {
		return fmt.Sprintf("%s.%s%s", movieNameWithoutExt, langInfo.LanguageCode, ext)
	}
	return fmt.Sprintf("%s%s", movieNameWithoutExt, ext)
}

func amountOfMultilingualSubtitles(subtitles []string) int {
	seen := make(map[string]int)
	for _, subtitle := range subtitles {
		seen[StripLangAndExtension(subtitle)]++
	}

	return len(seen)
}

func matchExternalApiResponse(
	query model.VideoMetadata,
	resultsByProvider map[string][]model.ExternalApiResponse,
) (model.ExternalApiResponse, error) {
	var best externalApiResponseScore
	for _, results := range resultsByProvider {
		for _, result := range results {
			c := compareExternalApiResponses(query.Title, query.Year, result)
			if c.Score > best.Score {
				best = c
			}
		}
	}

	if best.Score >= compareExternalApiResponseThreshold {
		return best.Result, nil
	}

	return model.ExternalApiResponse{}, model.ErrNoMatch
}

type externalApiResponseScore struct {
	Result model.ExternalApiResponse
	Score  float64
}

const (
	compareExternalApiResponseThreshold          = 0.75
	compareExternalApiResponseYearDiff   float64 = 5.0
	compareExternalApiResponseYearWeight         = 0.15
	compareExternalApiResponseNameWeight         = 0.85
)

func compareExternalApiResponses(
	queryTitle string,
	queryYear int,
	result model.ExternalApiResponse,
) externalApiResponseScore {
	normalizedQueryTitle := NormalizeName(queryTitle)
	normalizedResultTitle := NormalizeName(result.Name)
	nameScore := similarity(normalizedQueryTitle, normalizedResultTitle)

	totalScore := nameScore
	if queryYear != 0 && result.Year != 0 {
		yearDiff := math.Abs(float64(queryYear - result.Year))
		yearScore := math.Max(0, 1.0-yearDiff/compareExternalApiResponseYearDiff)
		totalScore = compareExternalApiResponseNameWeight*nameScore + compareExternalApiResponseYearWeight*yearScore
	}

	return externalApiResponseScore{Result: result, Score: totalScore}
}

func MatchLibraryItems(query model.VideoMetadata, items map[string]string) (string, float64, error) {
	var best libraryItemScore
	for dir, normalizedName := range items {
		year := 0
		yearMatch := yearInParensRegex.FindStringSubmatch(dir)
		if len(yearMatch) > 0 {
			year, _ = strconv.Atoi(yearMatch[1])
		}

		c := compareLibraryItems(query.Title, query.Year, normalizedName, year, dir)
		if c.Score > best.Score {
			best = c
		}
	}

	if best.Score >= compareLibraryItemsThreshold {
		return best.Dir, best.Score, nil
	}

	return "", 0, model.ErrNoMatch
}

type libraryItemScore struct {
	Dir   string
	Score float64
}

const (
	compareLibraryItemsThreshold          = 0.8
	compareLibraryItemsYearDiff   float64 = 15.0
	compareLibraryItemsYearWeight         = 0.15
	compareLibraryItemsNameWeight         = 0.85
)

var sequelSuffixRegex = regexp.MustCompile(`\s?(?:\d+|II|III|IV|VI{0,3}|IX|X)$`)

func hasSequelSuffix(title string) bool {
	return sequelSuffixRegex.MatchString(title)
}

func stripSequelSuffix(title string) string {
	return strings.TrimSpace(sequelSuffixRegex.ReplaceAllString(title, ""))
}

func compareLibraryItems(
	queryTitle string,
	queryYear int,
	libraryTitle string,
	libraryYear int,
	dir string,
) libraryItemScore {
	normalizedQueryTitle := NormalizeName(queryTitle)
	normalizedResultTitle := NormalizeName(libraryTitle)

	// Penalize if one title is a numbered sequel of the other.
	// e.g. "Scream" vs "Scream 2" — strip suffix from the sequel and check
	// if it then becomes identical to the base title.
	queryHasSuffix := hasSequelSuffix(normalizedQueryTitle)
	resultHasSuffix := hasSequelSuffix(normalizedResultTitle)

	if queryHasSuffix != resultHasSuffix {
		// Exactly one of them has a sequel suffix
		strippedQuery := stripSequelSuffix(normalizedQueryTitle)
		strippedResult := stripSequelSuffix(normalizedResultTitle)
		if strippedQuery == strippedResult {
			// One is clearly a sequel of the other — hard disqualify
			return libraryItemScore{Dir: dir, Score: 0}
		}
	}

	nameScore := similarity(normalizedQueryTitle, normalizedResultTitle)

	yearDiff := math.Abs(float64(queryYear - libraryYear))
	yearScore := math.Max(0, 1.0-yearDiff/compareLibraryItemsYearDiff)
	totalScore := compareLibraryItemsNameWeight*nameScore + compareLibraryItemsYearWeight*yearScore

	return libraryItemScore{
		Dir:   dir,
		Score: totalScore,
	}
}

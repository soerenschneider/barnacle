package media

import (
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/agnivade/levenshtein"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

const MinConfidence = 0.7

var (
	// Match year in parentheses at the end: " (YYYY)".
	yearInParensRegex = regexp.MustCompile(`\s*\((\d{4})\)\s*$`)
	// Match standalone year at the end: " YYYY".
	yearStandaloneRegex = regexp.MustCompile(`\s+(\d{4})\s*$`)
	latinRegex          = regexp.MustCompile(`[^\d\p{Latin}]`)

	defaultSambaReplacement = "_"
	replacer                = strings.NewReplacer(
		"<", defaultSambaReplacement,
		">", defaultSambaReplacement,
		":", defaultSambaReplacement,
		"\"", defaultSambaReplacement,
		"/", defaultSambaReplacement,
		"\\", defaultSambaReplacement,
		"|", defaultSambaReplacement,
		"?", defaultSambaReplacement,
		"*", defaultSambaReplacement,
	)
)

func NormalizeName(name string) string {
	name = stripTrailingYear(name)

	// Convert to lowercase first
	name = strings.ToLower(name)

	// Normalize Unicode: remove accents (é -> e, ñ -> n, etc.)
	name = removeAccents(name)

	// Remove non-alphanumeric characters (keeps digits and latin letters)
	name = latinRegex.ReplaceAllString(name, "")

	return name
}

// stripTrailingYear removes a plausible release year at the end of the name.
func stripTrailingYear(name string) string {
	currentYear := time.Now().Year()
	const firstMovieYear = 1900
	isPlausibleYear := func(s string) bool {
		year, _ := strconv.Atoi(s)
		return year >= firstMovieYear && year <= currentYear
	}

	// Priority 1: Try to remove year in parentheses at the end
	if match := yearInParensRegex.FindStringSubmatch(name); match != nil {
		if isPlausibleYear(match[1]) {
			return yearInParensRegex.ReplaceAllString(name, "")
		}
		return name
	}

	// Priority 2: If no parentheses, try standalone year at the end
	if match := yearStandaloneRegex.FindStringSubmatch(name); len(match) > 1 && isPlausibleYear(match[1]) {
		return yearStandaloneRegex.ReplaceAllString(name, "")
	}

	return name
}

func SanitizeName(input string) string {
	return replacer.Replace(input)
}

// removeAccents normalizes Unicode characters by removing accents/diacritics.
func removeAccents(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	result, _, _ := transform.String(t, s)
	return result
}

func NormalizeDirNames(dirs []string) map[string]string {
	normalizedDirs := make(map[string]string)
	for _, dir := range dirs {
		dirName := path.Base(dir)
		normalized := NormalizeName(dirName)
		if normalized != "" {
			normalizedDirs[dir] = normalized
		}
	}
	return normalizedDirs
}

func similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	d := levenshtein.ComputeDistance(a, b)
	maxLen := max(len(b), len(a))
	return 1.0 - float64(d)/float64(maxLen)
}

func removeExtension(name string) string {
	base := filepath.Base(name)          // file.de.txt
	ext := filepath.Ext(base)            // .txt
	return strings.TrimSuffix(base, ext) // file.de
}

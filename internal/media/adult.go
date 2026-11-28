package media

import (
	_ "embed"
	"regexp"
	"strconv"
	"strings"
)

var (
	//go:embed keywords/adult.txt
	adultKeywordsFile string
	//go:embed keywords/adult-weak.txt
	adultWeakKeywordsFile string

	tokenSeparator = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

const (
	// Number of weak keywords that are sufficient on their own.
	minWeakKeywords = 2

	// Length of each token of a "YY.MM.DD" date.
	dateTokenLen = 2
	// Number of tokens of a "YY.MM.DD" date.
	dateTokenCount = 3
	maxYear        = 99
	maxMonth       = 12
	maxDay         = 31
)

// AdultVerdict is the result of checking a release name for adult content.
type AdultVerdict struct {
	// Tagged is true if the release carries the scene tag "XXX", which is mandatory for adult scene releases.
	Tagged bool
	// Strong contains matched keywords that are unambiguous on their own, e.g. studio names.
	Strong []string
	// Weak contains matched keywords that are ordinary words or names that also appear in mainstream titles.
	Weak []string
	// DatePattern is true if the release contains a "YY.MM.DD" date, the naming scheme of adult scene releases.
	DatePattern bool
}

// IsCandidate returns true if any keyword matched. Candidates should be verified, e.g. by checking whether the release
// is a known movie or show.
func (v AdultVerdict) IsCandidate() bool {
	return v.Tagged || len(v.Strong) > 0 || len(v.Weak) > 0
}

// IsSufficient returns true if the signals are strong enough to consider the release adult content, given it could
// not be identified as a regular movie or show.
func (v AdultVerdict) IsSufficient() bool {
	if v.Tagged || len(v.Strong) > 0 {
		return true
	}
	return len(v.Weak) >= minWeakKeywords || (len(v.Weak) == 1 && v.DatePattern)
}

func (v AdultVerdict) Keywords() []string {
	ret := make([]string, 0, len(v.Strong)+len(v.Weak))
	ret = append(ret, v.Strong...)
	return append(ret, v.Weak...)
}

// AdultDetector detects adult content based on release names. Keywords are matched against whole tokens of a name
// (split on dots, dashes, spaces, ...) Instead of substrings, so "anal" matches "Jane.Doe.Anal" but not "Analyze.This".
type AdultDetector struct {
	// single-token keywords, also contains multi-token keywords written as one word, e.g. "alexistexas"
	single map[string]bool
	multi  [][]string
	weak   map[string]bool
}

// NewAdultDetector builds a detector from the built-in keywords, the given additional (strong) keywords and without
// the ignored keywords.
func NewAdultDetector(additional, ignored []string) *AdultDetector {
	d := &AdultDetector{
		single: make(map[string]bool),
		weak:   make(map[string]bool),
	}

	ignore := make(map[string]bool)
	for _, kw := range ignored {
		ignore[normalizeKeyword(kw)] = true
	}

	for _, kw := range parseKeywordFile(adultWeakKeywordsFile) {
		d.weak[kw] = true
	}
	for _, kw := range additional {
		// user supplied keywords are always considered strong
		delete(d.weak, normalizeKeyword(kw))
	}

	keywords := append(parseKeywordFile(adultKeywordsFile), additional...)
	for _, kw := range keywords {
		kw = normalizeKeyword(kw)
		if kw == "" || ignore[kw] {
			continue
		}

		tokens := strings.Fields(kw)
		if len(tokens) == 1 {
			d.single[kw] = true
			continue
		}
		d.multi = append(d.multi, tokens)
		joined := strings.Join(tokens, "")
		d.single[joined] = true
		if d.weak[kw] {
			d.weak[joined] = true
		}
	}

	return d
}

// Check checks the given names (e.g. file name and name of the release directory) for adult content.
func (d *AdultDetector) Check(names ...string) AdultVerdict {
	var verdict AdultVerdict
	seen := make(map[string]bool)
	add := func(kw string) {
		if seen[kw] {
			return
		}
		seen[kw] = true
		if d.weak[kw] {
			verdict.Weak = append(verdict.Weak, kw)
		} else {
			verdict.Strong = append(verdict.Strong, kw)
		}
	}

	for _, name := range names {
		tokens, tagged := lowerTokens(name)
		if tagged {
			verdict.Tagged = true
		}

		for _, t := range tokens {
			if d.single[t] {
				add(t)
			}
		}

		for _, kw := range d.multi {
			if containsSequence(tokens, kw) {
				add(strings.Join(kw, " "))
			}
		}

		if hasDatePattern(tokens) {
			verdict.DatePattern = true
		}
	}

	return verdict
}

// lowerTokens tokenizes the name and returns the lower-cased tokens. The second return value is true if the name
// carries the scene tag "XXX".
func lowerTokens(name string) ([]string, bool) {
	tagged := false
	rawTokens := tokenize(name)
	tokens := make([]string, len(rawTokens))
	for i, t := range rawTokens {
		// case-sensitive on purpose: the scene tag is upper case, "xXx" is a regular movie
		if t == "XXX" {
			tagged = true
		}
		tokens[i] = strings.ToLower(t)
	}
	return tokens, tagged
}

func tokenize(name string) []string {
	return slicesWithoutEmpty(tokenSeparator.Split(name, -1))
}

func normalizeKeyword(kw string) string {
	return strings.Join(slicesWithoutEmpty(tokenSeparator.Split(strings.ToLower(kw), -1)), " ")
}

func parseKeywordFile(content string) []string {
	var ret []string
	for line := range strings.SplitSeq(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ret = append(ret, normalizeKeyword(line))
	}
	return ret
}

func slicesWithoutEmpty(s []string) []string {
	ret := s[:0]
	for _, v := range s {
		if v != "" {
			ret = append(ret, v)
		}
	}
	return ret
}

func containsSequence(tokens, seq []string) bool {
	for i := 0; i+len(seq) <= len(tokens); i++ {
		match := true
		for j := range seq {
			if tokens[i+j] != seq[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// hasDatePattern detects three consecutive two-digit tokens forming a plausible YY.MM.DD date.
func hasDatePattern(tokens []string) bool {
	twoDigits := func(s string, lower, upper int) bool {
		if len(s) != dateTokenLen {
			return false
		}
		n, err := strconv.Atoi(s)
		return err == nil && n >= lower && n <= upper
	}

	for i := 0; i+dateTokenCount <= len(tokens); i++ {
		if twoDigits(tokens[i], 0, maxYear) && twoDigits(tokens[i+1], 1, maxMonth) && twoDigits(tokens[i+2], 1, maxDay) {
			return true
		}
	}
	return false
}

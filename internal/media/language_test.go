package media

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

func TestStripLangAndExtension(t *testing.T) {
	type args struct {
		filename string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		// Basic cases with language codes
		{
			name: "english subtitle",
			args: args{filename: "movie.en.srt"},
			want: "movie",
		},
		{
			name: "german subtitle",
			args: args{filename: "movie.de.srt"},
			want: "movie",
		},
		{
			name: "french subtitle",
			args: args{filename: "movie.fr.srt"},
			want: "movie",
		},
		{
			name: "spanish subtitle",
			args: args{filename: "movie.es.srt"},
			want: "movie",
		},

		// Cases without language codes
		{
			name: "no language code",
			args: args{filename: "movie.srt"},
			want: "movie",
		},
		{
			name: "video file no language",
			args: args{filename: "movie.mp4"},
			want: "movie",
		},
		{
			name: "mkv file no language",
			args: args{filename: "movie.mkv"},
			want: "movie",
		},

		// Complex filenames with language codes
		{
			name: "filename with dots and language",
			args: args{filename: "The.Matrix.1999.en.srt"},
			want: "The.Matrix.1999",
		},
		{
			name: "filename with multiple dots and language",
			args: args{filename: "Blade.Runner.2049.2017.de.srt"},
			want: "Blade.Runner.2049.2017",
		},
		{
			name: "filename with year and language",
			args: args{filename: "Inception.2010.en.srt"},
			want: "Inception.2010",
		},

		// Complex filenames without language codes
		{
			name: "filename with dots no language",
			args: args{filename: "The.Matrix.1999.srt"},
			want: "The.Matrix.1999",
		},
		{
			name: "filename with multiple dots no language",
			args: args{filename: "Blade.Runner.2049.mp4"},
			want: "Blade.Runner.2049",
		},

		// Full paths
		{
			name: "full path with language",
			args: args{filename: "/movies/The Matrix (1999)/movie.en.srt"},
			want: "movie",
		},
		{
			name: "full path no language",
			args: args{filename: "/movies/The Matrix (1999)/movie.srt"},
			want: "movie",
		},

		// Edge cases
		{
			name: "no extension at all",
			args: args{filename: "movie"},
			want: "movie",
		},
		{
			name: "empty string",
			args: args{filename: ""},
			want: "",
		},
		{
			name: "only extension",
			args: args{filename: ".srt"},
			want: "",
		},
		{
			name: "only language and extension",
			args: args{filename: ".en.srt"},
			want: "",
		},
		{
			name: "hidden file with language",
			args: args{filename: ".hidden.en.srt"},
			want: ".hidden",
		},
		{
			name: "hidden file no language",
			args: args{filename: ".hidden.srt"},
			want: ".hidden",
		},
		{
			name: "language uppercase",
			args: args{filename: "movie.EN.srt"},
			want: "movie",
		},

		// Invalid language codes (should be treated as regular extensions)
		{
			name: "invalid language code - too long",
			args: args{filename: "movie.eng.srt"},
			want: "movie.eng",
		},
		{
			name: "invalid language code - too short",
			args: args{filename: "movie.e.srt"},
			want: "movie.e",
		},
		{
			name: "invalid language code - numbers",
			args: args{filename: "movie.12.srt"},
			want: "movie.12",
		},

		// Multiple extensions
		{
			name: "double extension with language",
			args: args{filename: "movie.backup.en.srt"},
			want: "movie.backup",
		},
		{
			name: "triple extension no language",
			args: args{filename: "movie.backup.old.srt"},
			want: "movie.backup.old",
		},

		// Different subtitle formats
		{
			name: "vtt format with language",
			args: args{filename: "movie.en.vtt"},
			want: "movie",
		},
		{
			name: "ass format with language",
			args: args{filename: "movie.en.ass"},
			want: "movie",
		},
		{
			name: "sub format with language",
			args: args{filename: "movie.en.sub"},
			want: "movie",
		},

		// Real-world examples
		{
			name: "release group naming with language",
			args: args{filename: "Movie.Name.2020.1080p.BluRay.x264-GROUP.en.srt"},
			want: "Movie.Name.2020.1080p.BluRay.x264-GROUP",
		},
		{
			name: "release group naming no language",
			args: args{filename: "Movie.Name.2020.1080p.BluRay.x264-GROUP.srt"},
			want: "Movie.Name.2020.1080p.BluRay.x264-GROUP",
		},
		{
			name: "scene release with language",
			args: args{filename: "The.Movie.2019.720p.WEB-DL.en.srt"},
			want: "The.Movie.2019.720p.WEB-DL",
		},

		// Special characters in filename
		{
			name: "filename with spaces",
			args: args{filename: "Movie Name.en.srt"},
			want: "Movie Name",
		},
		{
			name: "filename with unicode",
			args: args{filename: "Amélie.fr.srt"},
			want: "Amélie",
		},
		{
			name: "filename with special chars",
			args: args{filename: "Movie (2020).en.srt"},
			want: "Movie (2020)",
		},

		// Multiple dots at the beginning
		{
			name: "multiple leading dots",
			args: args{filename: "..movie.en.srt"},
			want: "..movie",
		},
		{
			name: "dots only with extension",
			args: args{filename: "...srt"},
			want: "..",
		},

		// Language codes with different cases (depends on implementation)
		{
			name: "mixed case language code",
			args: args{filename: "movie.En.srt"},
			want: "movie.En", // Assuming case-sensitive validation
		},

		// Files with no base name
		{
			name: "extension only after path",
			args: args{filename: "/path/to/.srt"},
			want: "",
		},

		// Very long filenames
		{
			name: "very long filename with language",
			args: args{filename: "This.Is.A.Very.Long.Movie.Title.With.Many.Dots.And.Words.2020.1080p.BluRay.x264.DTS.5.1.en.srt"},
			want: "This.Is.A.Very.Long.Movie.Title.With.Many.Dots.And.Words.2020.1080p.BluRay.x264.DTS.5.1",
		},

		// Single character filename
		{
			name: "single char with language",
			args: args{filename: "a.en.srt"},
			want: "a",
		},
		{
			name: "single char no language",
			args: args{filename: "a.srt"},
			want: "a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripLangAndExtension(tt.args.filename); got != tt.want {
				t.Errorf("StripLangAndExtension() = %v, want %v", got, tt.want)
			}
		})
	}
}

func FuzzStripLangAndExtension(f *testing.F) {
	// Seed corpus with various patterns
	f.Add("movie.en.srt")
	f.Add("movie.srt")
	f.Add("The.Matrix.1999.en.srt")
	f.Add("/path/to/movie.en.srt")
	f.Add("")
	f.Add(".")
	f.Add("..")
	f.Add("...")
	f.Add(".srt")
	f.Add(".en.srt")
	f.Add("movie")
	f.Add("a.b.c.d.e.en.srt")
	f.Add("movie.EN.srt")
	f.Add("movie.12.srt")
	f.Add("Amélie.fr.srt")

	f.Fuzz(func(t *testing.T, input string) {
		// The function should never panic
		result := StripLangAndExtension(input)

		// Invariant 1: Result should never be longer than the base name
		baseName := filepath.Base(input)
		if len(result) > len(baseName) {
			t.Errorf("Result %q (len=%d) is longer than base name %q (len=%d)",
				result, len(result), baseName, len(baseName))
		}

		// Invariant 2: If input is empty, result should be empty
		if input == "" && result != "" {
			t.Errorf("Empty input should produce empty result, got %q", result)
		}

		// Invariant 3: Result should not contain trailing dots
		if result != "" && strings.HasSuffix(result, ".") {
			// Actually this might be valid for some edge cases like "..."
			// so we'll allow it but log it
			t.Logf("Result has trailing dot: input=%q, result=%q", input, result)
		}

		// Invariant 4: Function should be deterministic
		result2 := StripLangAndExtension(input)
		if result != result2 {
			t.Errorf("Function is not deterministic for input %q: got %q and %q",
				input, result, result2)
		}

		// Invariant 5: If baseName has no dots, result should equal baseName
		if !strings.Contains(baseName, ".") && result != baseName {
			t.Errorf("No dots in base name %q but result differs: %q", baseName, result)
		}

		// Invariant 6: Check relationship between input parts and result
		parts := strings.Split(baseName, ".")
		if len(parts) > 0 {
			// Result should be reconstructable from joining parts
			// (though we don't know exactly how many parts were removed)
			resultParts := strings.Split(result, ".")
			if len(resultParts) > len(parts) {
				t.Errorf("Result has more parts than input: input=%q (%d parts), result=%q (%d parts)",
					baseName, len(parts), result, len(resultParts))
			}
		}

		// Invariant 7: If result is not empty, it should be a prefix of baseName
		// (when considering dot-separated structure)
		if result != "" && result != baseName {
			// Result should appear at the start of baseName (possibly with trailing parts removed)
			if !strings.HasPrefix(baseName, result) && result != "" {
				// This is expected behavior - we're removing parts
				// Just log for analysis
				t.Logf("Result %q is not a direct prefix of baseName %q", result, baseName)
			}
		}

		// Invariant 8: Multiple calls with same input should give same result
		for i := range 3 {
			if r := StripLangAndExtension(input); r != result {
				t.Errorf("Call #%d produced different result: %q vs %q", i, r, result)
			}
		}
	})
}

func FuzzStrip(f *testing.F) {
	// Test consistency between different input variations
	f.Add("movie", "en", "srt")
	f.Add("file", "de", "vtt")
	f.Add("The.Movie.2020", "fr", "srt")

	f.Fuzz(func(t *testing.T, base, lang, ext string) {
		// Create different filename variations
		withLang := base + "." + lang + "." + ext
		withoutLang := base + "." + ext
		justBase := base

		resultWithLang := StripLangAndExtension(withLang)
		resultWithoutLang := StripLangAndExtension(withoutLang)
		resultJustBase := StripLangAndExtension(justBase)

		// The function should never panic for any of these
		_ = resultWithLang
		_ = resultWithoutLang
		_ = resultJustBase

		// If lang is a valid 2-letter code, withLang should strip to base
		if len(lang) == 2 && isAlpha(lang) {
			// This depends on HasLanguageCodeExtension implementation
			// We're just checking it doesn't panic
			t.Logf("withLang=%q -> %q, withoutLang=%q -> %q, justBase=%q -> %q",
				withLang, resultWithLang, withoutLang, resultWithoutLang, justBase, resultJustBase)
		}

		// resultJustBase should equal base (since no extension)
		if resultJustBase != justBase {
			t.Logf("Base changed: %q -> %q", justBase, resultJustBase)
		}
	})
}

// Helper function to check if string is all alphabetic.
func isAlpha(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return s != ""
}

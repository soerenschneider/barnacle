package media

import (
	"path"
	"reflect"
	"strings"
	"testing"
	"unicode"
)

func Test_similarity(t *testing.T) {
	type args struct {
		a string
		b string
	}
	tests := []struct {
		name string
		args args
		want float64
	}{
		// Identical strings
		{
			name: "identical strings",
			args: args{a: "hello", b: "hello"},
			want: 1.0,
		},
		{
			name: "identical empty strings",
			args: args{a: "", b: ""},
			want: 1.0,
		},
		{
			name: "identical long strings",
			args: args{a: "thematrix", b: "thematrix"},
			want: 1.0,
		},

		// Completely different strings
		{
			name: "completely different same length",
			args: args{a: "abc", b: "xyz"},
			want: 0.0,
		},
		{
			name: "one empty string",
			args: args{a: "hello", b: ""},
			want: 0.0,
		},
		{
			name: "other empty string",
			args: args{a: "", b: "world"},
			want: 0.0,
		},

		// Single character differences
		{
			name: "one character difference",
			args: args{a: "hello", b: "hallo"},
			want: 0.8, // 1 edit in 5 chars = 4/5 = 0.8
		},
		{
			name: "one character missing",
			args: args{a: "hello", b: "helo"},
			want: 0.8, // 1 deletion in 5 chars = 4/5 = 0.8
		},
		{
			name: "one character extra",
			args: args{a: "hello", b: "helllo"},
			want: 0.8333333333333334, // 1 insertion in 6 chars = 5/6
		},

		// Movie title similarities
		{
			name: "similar movie titles",
			args: args{a: "bladerunner2049", b: "bladerunner"},
			want: 0.7333333333333333, // 4 chars difference in 15 chars = 11/15
		},
		{
			name: "very similar titles",
			args: args{a: "thematrix", b: "thematrixreloaded"},
			want: 0.5294117647058824, // 8 chars difference in 17 chars = 9/17
		},
		{
			name: "typo in movie title",
			args: args{a: "inception", b: "inceptio"},
			want: 0.8888888888888888, // 1 char difference in 9 chars = 8/9
		},

		// Case sensitivity (assuming normalized input)
		{
			name: "same content different case",
			args: args{a: "matrix", b: "MATRIX"},
			want: 0.0, // Completely different due to case
		},
		{
			name: "lowercase vs lowercase",
			args: args{a: "matrix", b: "matrix"},
			want: 1.0,
		},

		// Different lengths
		{
			name: "significantly different lengths",
			args: args{a: "a", b: "abcdefghij"},
			want: 0.1, // 9 edits in 10 chars = 1/10
		},
		{
			name: "short vs long similar",
			args: args{a: "the", b: "theater"},
			want: 0.42857142857142855, // 4 edits in 7 chars = 3/7
		},

		// Transpositions
		{
			name: "transposed characters",
			args: args{a: "abcd", b: "abdc"},
			want: 0.5, // 2 edits (delete+insert) in 4 chars = 2/4 (depending on Levenshtein implementation)
		},

		// Real-world movie examples
		{
			name: "godfather vs godfather2",
			args: args{a: "thegodfather", b: "thegodfather2"},
			want: 0.9230769230769231, // 1 char difference in 13 chars = 12/13
		},
		{
			name: "starwars variations",
			args: args{a: "starwars", b: "starwarsanewhope"},
			want: 0.5, // 8 chars difference in 16 chars = 8/16
		},
		{
			name: "close match with year",
			args: args{a: "inception2010", b: "inception"},
			want: 0.6923076923076923, // 4 chars difference in 13 chars = 9/13
		},

		// Edge cases
		{
			name: "single character strings same",
			args: args{a: "a", b: "a"},
			want: 1.0,
		},
		{
			name: "single character strings different",
			args: args{a: "a", b: "b"},
			want: 0.0,
		},
		{
			name: "numbers",
			args: args{a: "2049", b: "2019"},
			want: 0.75, // 1 edits in 4 chars = 3/4
		},

		// Substring relationships
		{
			name: "b is prefix of a",
			args: args{a: "wonderful", b: "wonder"},
			want: 0.6666666666666667, // 3 chars difference in 9 chars = 6/9
		},
		{
			name: "a is prefix of b",
			args: args{a: "wonder", b: "wonderful"},
			want: 0.6666666666666667, // 3 chars difference in 9 chars = 6/9
		},

		// High similarity threshold tests
		{
			name: "90% similar",
			args: args{a: "abcdefghij", b: "abcdefghik"},
			want: 0.9, // 1 edit in 10 chars = 9/10
		},
		{
			name: "80% similar",
			args: args{a: "abcdefghij", b: "abcdefghkl"},
			want: 0.8, // 2 edits in 10 chars = 8/10
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := similarity(tt.args.a, tt.args.b)
			// Use approximate equality for floating point comparison
			if !floatEquals(got, tt.want, 0.0000001) {
				t.Errorf("similarity() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_removeExtension(t *testing.T) {
	type args struct {
		name string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "simple file",
			args: args{name: "file.txt"},
			want: "file",
		},
		{
			name: "multiple extensions",
			args: args{name: "file.de.txt"},
			want: "file.de",
		},
		{
			name: "path with directories",
			args: args{name: "/home/user/file.txt"},
			want: "file",
		},
		{
			name: "no extension",
			args: args{name: "file"},
			want: "file",
		},
		{
			name: "hidden file with extension",
			args: args{name: ".config.json"},
			want: ".config",
		},
		{
			name: "empty string",
			args: args{name: ""},
			want: "",
		},
		{
			name: "directory path",
			args: args{name: "/home/user/folder/"},
			want: "folder",
		},
		{
			name: "file with multiple dots",
			args: args{name: "archive.tar.gz"},
			want: "archive.tar",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := removeExtension(tt.args.name); got != tt.want {
				t.Errorf("removeExtension() = %v, want %v", got, tt.want)
			}
		})
	}
}

func FuzzNormalizeDirNames(f *testing.F) {
	// Seed corpus with various directory path patterns
	f.Add("/movies/The Matrix (1999)")
	f.Add("/movies/Blade Runner 2049 (2017)")
	f.Add("")
	f.Add("/")
	f.Add(".")
	f.Add("/movies/Amélie (2001)")
	f.Add(`C:\Movies\Inception (2010)`)
	f.Add("/movies/Star Wars: Episode IV (1977)")
	f.Add("/movies/")
	f.Add("Movie (1850)")
	f.Add("/a/b/c/d/e/Very Long Path/Movie Name (2020)")

	f.Fuzz(func(t *testing.T, input string) {
		// Test with single input
		dirs := []string{input}

		// The function should never panic
		result := NormalizeDirNames(dirs)

		// Invariant 1: Result should always be a non-nil map
		if result == nil {
			t.Errorf("NormalizeDirNames returned nil map for input %q", input)
		}

		// Invariant 2: Result should have at most 1 entry for single input
		if len(result) > 1 {
			t.Errorf("NormalizeDirNames returned %d entries for single input %q, expected at most 1",
				len(result), input)
		}

		// Invariant 3: All values should be lowercase
		for _, val := range result {
			if val != strings.ToLower(val) {
				t.Errorf("Value %q is not lowercase for input %q", val, input)
			}
		}

		// Invariant 4: All values should contain only digits and latin letters (no special chars)
		for _, val := range result {
			for _, r := range val {
				if !unicode.IsDigit(r) && !unicode.Is(unicode.Latin, r) {
					t.Errorf("Value %q contains non-alphanumeric character %q for input %q",
						val, r, input)
				}
			}
		}

		// Invariant 5: All keys should be the original input
		for key := range result {
			if key != input {
				t.Errorf("Key %q does not match input %q", key, input)
			}
		}

		// Invariant 6: Function should be deterministic
		result2 := NormalizeDirNames(dirs)
		if !reflect.DeepEqual(result, result2) {
			t.Errorf("Function is not deterministic for input %q: got %v and %v",
				input, result, result2)
		}

		// Invariant 7: Empty input should produce empty map
		emptyResult := NormalizeDirNames([]string{})
		if len(emptyResult) != 0 {
			t.Errorf("Empty input should produce empty map, got %v", emptyResult)
		}

		// Invariant 8: Nil input should produce empty map
		nilResult := NormalizeDirNames(nil)
		if len(nilResult) != 0 {
			t.Errorf("Nil input should produce empty map, got %v", nilResult)
		}

		// Invariant 9: Test with multiple identical inputs (should have only 1 entry - keys are paths)
		multiDirs := []string{input, input, input}
		multiResult := NormalizeDirNames(multiDirs)
		if len(multiResult) > 1 {
			t.Errorf("Multiple identical inputs should produce at most 1 entry, got %d for %q",
				len(multiResult), input)
		}

		// Invariant 10: Normalized value should not be longer than the base name
		baseName := path.Base(input)
		for _, val := range result {
			if len(val) > len(baseName) {
				t.Errorf("Normalized value %q (len=%d) is longer than base name %q (len=%d)",
					val, len(val), baseName, len(baseName))
			}
		}
	})
}

func FuzzNormalizeDirNamesMultiple(f *testing.F) {
	// Seed corpus for testing with multiple directories
	f.Add("/movies/Movie1 (2020)", "/movies/Movie2 (2021)")
	f.Add("", "")
	f.Add("/path1", "/path2")
	f.Add("Movie (1999)", "Movie (1999)") // Duplicates

	f.Fuzz(func(t *testing.T, input1, input2 string) {
		dirs := []string{input1, input2}

		// The function should never panic
		result := NormalizeDirNames(dirs)

		// Invariant 1: Result should always be a non-nil map
		if result == nil {
			t.Error("NormalizeDirNames returned nil map")
		}

		// Invariant 2: Result should have at most 2 entries (could be less if inputs are identical paths)
		if len(result) > 2 {
			t.Errorf("NormalizeDirNames returned %d entries for 2 inputs, expected at most 2",
				len(result))
		}

		// Invariant 3: All values lowercase and alphanumeric only
		for _, val := range result {
			if val != strings.ToLower(val) {
				t.Errorf("Value %q is not lowercase", val)
			}
			for _, r := range val {
				if !unicode.IsDigit(r) && !unicode.Is(unicode.Latin, r) {
					t.Errorf("Value %q contains non-alphanumeric character %q", val, r)
				}
			}
		}

		// Invariant 4: All keys should be one of the original inputs
		for key := range result {
			if key != input1 && key != input2 {
				t.Errorf("Key %q is not one of the inputs %q or %q", key, input1, input2)
			}
		}

		// Invariant 5: If both inputs are the same valid path, map should have exactly 1 entry
		// with the normalized value for that path
		norm1 := NormalizeName(path.Base(input1))
		norm2 := NormalizeName(path.Base(input2))
		if input1 == input2 && norm1 != "" {
			// Identical paths collapse to one key
			if len(result) > 1 {
				t.Errorf("Identical inputs should produce at most 1 entry but map has %d entries: %v", len(result), result)
			}
			if val, exists := result[input1]; exists && val != norm1 {
				t.Errorf("For identical inputs, expected normalized value %q but got %q", norm1, val)
			}
		}

		// Invariant 6: Function should be deterministic
		_ = norm2 // used above for symmetry, silence unused warning
		result2 := NormalizeDirNames(dirs)
		if !reflect.DeepEqual(result, result2) {
			t.Errorf("Function is not deterministic: got %v and %v", result, result2)
		}
	})
}

func TestNormalizeDirNames(t *testing.T) {
	type args struct {
		dirs []string
	}
	tests := []struct {
		name string
		args args
		want map[string]string
	}{
		// Basic cases
		{
			name: "single directory with year",
			args: args{
				dirs: []string{"/movies/The Matrix (1999)"},
			},
			want: map[string]string{
				"/movies/The Matrix (1999)": "thematrix",
			},
		},
		{
			name: "multiple directories",
			args: args{
				dirs: []string{
					"/movies/The Matrix (1999)",
					"/movies/Inception (2010)",
					"/movies/Interstellar (2014)",
				},
			},
			want: map[string]string{
				"/movies/The Matrix (1999)":   "thematrix",
				"/movies/Inception (2010)":    "inception",
				"/movies/Interstellar (2014)": "interstellar",
			},
		},

		// Empty and nil cases
		{
			name: "empty slice",
			args: args{
				dirs: []string{},
			},
			want: map[string]string{},
		},
		{
			name: "nil slice",
			args: args{
				dirs: nil,
			},
			want: map[string]string{},
		},

		// Path variations
		{
			name: "directories with different path depths",
			args: args{
				dirs: []string{
					"/movies/The Godfather (1972)",
					"/media/movies/action/Die Hard (1988)",
					"Pulp Fiction (1994)",
				},
			},
			want: map[string]string{
				"/movies/The Godfather (1972)":         "thegodfather",
				"/media/movies/action/Die Hard (1988)": "diehard",
				"Pulp Fiction (1994)":                  "pulpfiction",
			},
		},
		{
			name: "directories with trailing slashes",
			args: args{
				dirs: []string{
					"/movies/Fight Club (1999)/",
					"/movies/The Matrix (1999)/",
				},
			},
			want: map[string]string{
				"/movies/Fight Club (1999)/": "fightclub",
				"/movies/The Matrix (1999)/": "thematrix",
			},
		},

		// Special characters and unicode
		{
			name: "directories with special characters",
			args: args{
				dirs: []string{
					"/movies/Star Wars: Episode IV (1977)",
					"/movies/Fast & Furious (2009)",
					"/movies/Se7en (1995)",
				},
			},
			want: map[string]string{
				"/movies/Star Wars: Episode IV (1977)": "starwarsepisodeiv",
				"/movies/Fast & Furious (2009)":        "fastfurious",
				"/movies/Se7en (1995)":                 "se7en",
			},
		},
		{
			name: "directories with unicode characters",
			args: args{
				dirs: []string{
					"/movies/Amélie (2001)",
					"/movies/El Laberinto del Fauno (2006)",
				},
			},
			want: map[string]string{
				"/movies/Amélie (2001)":                 "amelie",
				"/movies/El Laberinto del Fauno (2006)": "ellaberintodelfauno",
			},
		},

		// Year variations
		{
			name: "directories with year in title and parentheses",
			args: args{
				dirs: []string{
					"/movies/Blade Runner 2049 (2017)",
					"/movies/2001: A Space Odyssey (1968)",
					"/movies/1917 (2019)",
				},
			},
			want: map[string]string{
				"/movies/Blade Runner 2049 (2017)":     "bladerunner2049",
				"/movies/2001: A Space Odyssey (1968)": "2001aspaceodyssey",
				"/movies/1917 (2019)":                  "1917",
			},
		},
		{
			name: "directories without years",
			args: args{
				dirs: []string{
					"/movies/Inception",
					"/movies/The Dark Knight",
				},
			},
			want: map[string]string{
				"/movies/Inception":       "inception",
				"/movies/The Dark Knight": "thedarkknight",
			},
		},
		{
			name: "directories with invalid years",
			args: args{
				dirs: []string{
					"/movies/Ancient Movie (1850)",
					"/movies/Future Movie (3000)",
				},
			},
			want: map[string]string{
				"/movies/Ancient Movie (1850)": "ancientmovie1850",
				"/movies/Future Movie (3000)":  "futuremovie3000",
			},
		},

		// Duplicate handling (now all paths are preserved as keys)
		{
			name: "duplicate normalized names",
			args: args{
				dirs: []string{
					"/movies/version1/The Matrix (1999)",
					"/movies/version2/The Matrix (1999)",
					"/movies/version3/The Matrix (1999)",
				},
			},
			want: map[string]string{
				"/movies/version1/The Matrix (1999)": "thematrix",
				"/movies/version2/The Matrix (1999)": "thematrix",
				"/movies/version3/The Matrix (1999)": "thematrix",
			},
		},
		{
			name: "different movies that normalize to same name",
			args: args{
				dirs: []string{
					"/movies/The Movie (2000)",
					"/movies/The-Movie (2000)",
					"/movies/The_Movie (2000)",
				},
			},
			want: map[string]string{
				"/movies/The Movie (2000)": "themovie",
				"/movies/The-Movie (2000)": "themovie",
				"/movies/The_Movie (2000)": "themovie",
			},
		},

		// Real-world complex cases
		{
			name: "complex real-world directory names",
			args: args{
				dirs: []string{
					"/movies/The Lord of the Rings: The Fellowship of the Ring (2001)",
					"/movies/Pirates of the Caribbean: The Curse of the Black Pearl (2003)",
					"/movies/Dr. Strangelove or: How I Learned to Stop Worrying (1964)",
				},
			},
			want: map[string]string{
				"/movies/The Lord of the Rings: The Fellowship of the Ring (2001)":      "thelordoftheringsthefellowshipofthering",
				"/movies/Pirates of the Caribbean: The Curse of the Black Pearl (2003)": "piratesofthecaribbeanthecurseoftheblackpearl",
				"/movies/Dr. Strangelove or: How I Learned to Stop Worrying (1964)":     "drstrangeloveorhowilearnedtostopworrying",
			},
		},

		// Edge cases with path.Base behavior
		{
			name: "root directory",
			args: args{
				dirs: []string{"/"},
			},
			want: map[string]string{},
		},
		{
			name: "current directory marker",
			args: args{
				dirs: []string{"."},
			},
			want: map[string]string{},
		},
		{
			name: "single movie name no path",
			args: args{
				dirs: []string{"Inception (2010)"},
			},
			want: map[string]string{
				"Inception (2010)": "inception",
			},
		},

		// Mixed valid and edge cases
		{
			name: "mixed valid movies and edge cases",
			args: args{
				dirs: []string{
					"/movies/The Matrix (1999)",
					"",
					"/movies/Inception (2010)",
				},
			},
			want: map[string]string{
				"/movies/The Matrix (1999)": "thematrix",
				"/movies/Inception (2010)":  "inception",
			},
		},

		// Large dataset simulation
		{
			name: "many directories",
			args: args{
				dirs: []string{
					"/movies/The Shawshank Redemption (1994)",
					"/movies/The Godfather (1972)",
					"/movies/The Dark Knight (2008)",
					"/movies/12 Angry Men (1957)",
					"/movies/Schindler's List (1993)",
					"/movies/The Lord of the Rings: The Return of the King (2003)",
					"/movies/Pulp Fiction (1994)",
					"/movies/Forrest Gump (1994)",
					"/movies/Fight Club (1999)",
					"/movies/Inception (2010)",
				},
			},
			want: map[string]string{
				"/movies/The Shawshank Redemption (1994)":                      "theshawshankredemption",
				"/movies/The Godfather (1972)":                                 "thegodfather",
				"/movies/The Dark Knight (2008)":                               "thedarkknight",
				"/movies/12 Angry Men (1957)":                                  "12angrymen",
				"/movies/Schindler's List (1993)":                              "schindlerslist",
				"/movies/The Lord of the Rings: The Return of the King (2003)": "thelordoftheringsthereturnoftheking",
				"/movies/Pulp Fiction (1994)":                                  "pulpfiction",
				"/movies/Forrest Gump (1994)":                                  "forrestgump",
				"/movies/Fight Club (1999)":                                    "fightclub",
				"/movies/Inception (2010)":                                     "inception",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeDirNames(tt.args.dirs)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NormalizeDirNames() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_removeAccents(t *testing.T) {
	type args struct {
		s string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "no accents",
			args: args{s: "hello world"},
			want: "hello world",
		},
		{
			name: "simple accents",
			args: args{s: "café"},
			want: "cafe",
		},
		{
			name: "multiple accented characters",
			args: args{s: "àéîõü"},
			want: "aeiou",
		},
		{
			name: "german umlauts",
			args: args{s: "äöü ÄÖÜ"},
			want: "aou AOU",
		},
		{
			name: "spanish sentence",
			args: args{s: "El niño comió piñata"},
			want: "El nino comio pinata",
		},
		{
			name: "portuguese accents",
			args: args{s: "ação informação"},
			want: "acao informacao",
		},
		{
			name: "mixed sentence",
			args: args{s: "Crème brûlée is delicious"},
			want: "Creme brulee is delicious",
		},
		{
			name: "unicode combining characters",
			args: args{s: "e\u0301"}, // "é" composed manually
			want: "e",
		},
		{
			name: "empty string",
			args: args{s: ""},
			want: "",
		},
		{
			name: "numbers and punctuation",
			args: args{s: "123 café!"},
			want: "123 cafe!",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := removeAccents(tt.args.s); got != tt.want {
				t.Errorf("removeAccents() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNormalizeName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "movie with year in parentheses",
			input: "The Matrix (1999)",
			want:  "thematrix",
		},
		{
			name:  "movie with year number in title and parentheses",
			input: "Blade Runner 2049 (2017)",
			want:  "bladerunner2049",
		},
		{
			name:  "movie with multiple numbers and year in parentheses",
			input: "2001: A Space Odyssey (1968)",
			want:  "2001aspaceodyssey",
		},
		{
			name:  "movie future year and with standalone year at end",
			input: "blade runner 2049 2017",
			want:  "bladerunner2049",
		},
		{
			name:  "movie with standalone year at end",
			input: "blade runner 2020 2017",
			want:  "bladerunner2020",
		},
		{
			name:  "movie with only year at end",
			input: "The Godfather 1972",
			want:  "thegodfather",
		},
		{
			name:  "year too old (before first movie)",
			input: "Ancient Times (1850)",
			want:  "ancienttimes1850", // keeps 1850 as it's invalid
		},
		{
			name:  "year in future",
			input: "Future Movie (2099)",
			want:  "futuremovie2099", // keeps future year
		},
		{
			name:  "year in middle of title",
			input: "War of 1812 (2020)",
			want:  "warof1812",
		},
		{
			name:  "multiple years in title",
			input: "1917 (2019)",
			want:  "1917",
		},
		{
			name:  "extra whitespace around parentheses",
			input: "The Shining   (1980)  ",
			want:  "theshining",
		},
		{
			name:  "special characters",
			input: "Star Wars: Episode IV - A New Hope (1977)",
			want:  "starwarsepisodeivanewhope",
		},
		{
			name:  "unicode characters",
			input: "Amélie (2001)",
			want:  "amelie",
		},
		{
			name:  "no year present",
			input: "Inception",
			want:  "inception",
		},
		{
			name:  "no year",
			input: "Apollo 13",
			want:  "apollo13",
		},
		{
			name:  "number and year in movie",
			input: "Apollo 13 1995",
			want:  "apollo13",
		},
		{
			name:  "current year",
			input: "New Movie (2026)",
			want:  "newmovie",
		},
		{
			name:  "parentheses with non-year",
			input: "Movie (Director)",
			want:  "moviedirector",
		},
		{
			name:  "parentheses with short number",
			input: "Movie (123)",
			want:  "movie123",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "only year in parentheses",
			input: "(2020)",
			want:  "",
		},
		{
			name:  "long title with multiple elements",
			input: "The Lord of the Rings: The Fellowship of the Ring (2001)",
			want:  "thelordoftheringsthefellowshipofthering",
		},
		{
			name:  "title with ampersand",
			input: "Fast & Furious (2009)",
			want:  "fastfurious",
		},
		{
			name:  "title with numbers and symbols",
			input: "Se7en (1995)",
			want:  "se7en",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeName(tt.input)
			if got != tt.want {
				t.Errorf("NormalizeName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func FuzzNormalizeName(f *testing.F) {
	// Seed corpus with various inputs
	f.Add("The Matrix (1999)")
	f.Add("Blade Runner 2049 (2017)")
	f.Add("2001: A Space Odyssey (1968)")
	f.Add("blade runner 2049 2017")
	f.Add("Movie (1850)")  // Too old
	f.Add("Future (3000)") // Too far in future
	f.Add("")
	f.Add("Amélie (2001)")
	f.Add("Movie (abc)")
	f.Add("123 (456) 789 (2020)")

	f.Fuzz(func(t *testing.T, input string) {
		// The function should never panic
		result := NormalizeName(input)

		// Invariants to check:

		// 1. Result should always be lowercase
		if result != strings.ToLower(result) {
			t.Errorf("Result is not lowercase: %q -> %q", input, result)
		}

		// 2. Result should not contain special characters (except digits and latin letters)
		for _, r := range result {
			if !unicode.IsDigit(r) && !unicode.Is(unicode.Latin, r) {
				t.Errorf("Result contains non-alphanumeric character %q: %q -> %q", r, input, result)
			}
		}

		// 3. Result should not be longer than input
		if len(result) > len(input) {
			t.Errorf("Result is longer than input: %q (len=%d) -> %q (len=%d)",
				input, len(input), result, len(result))
		}

		// 4. A valid year in parentheses at the end should be removed. This can't easily be verified after
		// normalization, the inputs are covered by the panic and determinism checks only.

		// 5. Function should be deterministic
		result2 := NormalizeName(input)
		if result != result2 {
			t.Errorf("Function is not deterministic: %q produced %q and %q", input, result, result2)
		}
	})
}

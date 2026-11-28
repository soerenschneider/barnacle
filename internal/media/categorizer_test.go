package media

import (
	"math"
	"reflect"
	"testing"

	"github.com/soerenschneider/barnacle/internal/model"
)

func Test_scoreCandidate(t *testing.T) {
	type args struct {
		queryTitle string
		queryYear  int
		result     model.ExternalApiResponse
	}
	tests := []struct {
		name      string
		args      args
		wantScore float64
	}{
		// --- Name matching, no year involved ---
		{
			name: "exact name match, no year",
			args: args{
				queryTitle: "the matrix",
				queryYear:  0,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 0},
			},
			wantScore: 1.0,
		},
		{
			name: "completely different name, no year",
			args: args{
				queryTitle: "the matrix",
				queryYear:  0,
				result:     model.ExternalApiResponse{Name: "finding nemo", Year: 0},
			},
			wantScore: 0.0,
		},
		{
			name: "similar name with typo, no year",
			args: args{
				queryTitle: "the matrix",
				queryYear:  0,
				result:     model.ExternalApiResponse{Name: "the matrox", Year: 0},
			},
			wantScore: 0.8889,
		},
		{
			name: "empty query title",
			args: args{
				queryTitle: "",
				queryYear:  0,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 0},
			},
			wantScore: 0.0,
		},
		{
			name: "both titles empty",
			args: args{
				queryTitle: "",
				queryYear:  0,
				result:     model.ExternalApiResponse{Name: "", Year: 0},
			},
			wantScore: 1.0,
		},

		// --- Year matching ---
		{
			name: "exact name and exact year",
			args: args{
				queryTitle: "the matrix",
				queryYear:  1999,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			},
			wantScore: 1.0, // 0.85*1.0 + 0.15*1.0
		},
		{
			name: "exact name, year off by 1",
			args: args{
				queryTitle: "the matrix",
				queryYear:  1999,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 2000},
			},
			wantScore: 0.97, // 0.85*1.0 + 0.15*0.8
		},
		{
			name: "exact name, year off by 5 (boundary)",
			args: args{
				queryTitle: "the matrix",
				queryYear:  1999,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 2004},
			},
			wantScore: 0.85, // 0.85*1.0 + 0.15*0.0 — year score bottoms out at 0
		},
		{
			name: "exact name, year off by more than 5",
			args: args{
				queryTitle: "the matrix",
				queryYear:  1999,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 2010},
			},
			wantScore: 0.85, // year score clamped to 0, same as off-by-5
		},
		{
			name: "exact name, year in past (negative diff)",
			args: args{
				queryTitle: "the matrix",
				queryYear:  2000,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			},
			wantScore: 0.97, // math.Abs handles negative diff — same as off by 1
		},

		// --- Year fallback behavior ---
		{
			name: "query year is 0, result has year — should ignore year",
			args: args{
				queryTitle: "the matrix",
				queryYear:  0,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			},
			wantScore: 1.0, // name-only scoring
		},
		{
			name: "query has year, result year is 0 — should ignore year",
			args: args{
				queryTitle: "the matrix",
				queryYear:  1999,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 0},
			},
			wantScore: 1.0, // name-only scoring, don't penalize missing data
		},
		{
			name: "both years are 0 — name only scoring",
			args: args{
				queryTitle: "the matrix",
				queryYear:  0,
				result:     model.ExternalApiResponse{Name: "the matrix", Year: 0},
			},
			wantScore: 1.0,
		},

		// --- Combined name + year scenarios ---
		{
			name: "similar name, exact year",
			args: args{
				queryTitle: "the matrix",
				queryYear:  1999,
				result:     model.ExternalApiResponse{Name: "the matrox", Year: 1999},
			},
			wantScore: 0.9, // 0.85 * 8/9 + 0.15*1.0 — year saves a weak name match
		},
		{
			name: "similar name, wrong year",
			args: args{
				queryTitle: "the matrix",
				queryYear:  1999,
				result:     model.ExternalApiResponse{Name: "the matrox", Year: 2010},
			},
			wantScore: 0.7556, // 0.85 * 8/9 + 0.1*0.0 — both signals weak
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compareExternalApiResponses(tt.args.queryTitle, tt.args.queryYear, tt.args.result)
			if math.Abs(got.Score-tt.wantScore) > 0.01 {
				t.Errorf("compareExternalApiResponses() score = %.4f, want %.4f", got.Score, tt.wantScore)
			}
		})
	}
}

func Test_pickBestResult(t *testing.T) {
	type args struct {
		query             model.VideoMetadata
		resultsByProvider map[string][]model.ExternalApiResponse
	}
	tests := []struct {
		name    string
		args    args
		want    model.ExternalApiResponse
		wantErr bool
	}{
		// --- No results ---
		{
			name: "empty resultsByProvider returns error",
			args: args{
				query:             model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{},
			},
			want:    model.ExternalApiResponse{},
			wantErr: true,
		},
		{
			name: "provider with empty results slice returns error",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {},
				},
			},
			want:    model.ExternalApiResponse{},
			wantErr: true,
		},

		// --- Single provider ---
		{
			name: "single provider, exact match",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "the matrix", Year: 1999},
					},
				},
			},
			want:    model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			wantErr: false,
		},
		{
			name: "single provider, best result is picked from multiple",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "the matrix reloaded", Year: 2003},
						{Name: "the matrix", Year: 1999},
						{Name: "the matrix revolutions", Year: 2003},
					},
				},
			},
			want:    model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			wantErr: false,
		},
		{
			name: "single provider, no result above threshold returns error",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "finding nemo", Year: 2003},
						{Name: "toy story", Year: 1995},
					},
				},
			},
			want:    model.ExternalApiResponse{},
			wantErr: true,
		},

		// --- Multiple providers ---
		{
			name: "best result is picked across multiple providers",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "the matrix reloaded", Year: 2003},
					},
					"providerB": {
						{Name: "the matrix", Year: 1999},
					},
				},
			},
			want:    model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			wantErr: false,
		},
		{
			name: "multiple providers, none above threshold returns error",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "finding nemo", Year: 2003},
					},
					"providerB": {
						{Name: "toy story", Year: 1995},
					},
				},
			},
			want:    model.ExternalApiResponse{},
			wantErr: true,
		},
		{
			name: "multiple providers, only one has a match above threshold",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "finding nemo", Year: 2003},
					},
					"providerB": {
						{Name: "the matrix", Year: 1999},
					},
				},
			},
			want:    model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			wantErr: false,
		},

		// --- Year behavior ---
		{
			name: "no query year, matches on name only",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 0},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "the matrix", Year: 1999},
					},
				},
			},
			want:    model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			wantErr: false,
		},
		{
			name: "year helps pick correct entry from similarly named results",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "the matrix", Year: 1999},
						{Name: "the matrix", Year: 2000},
					},
				},
			},
			want:    model.ExternalApiResponse{Name: "the matrix", Year: 1999},
			wantErr: false,
		},
		{
			name: "typo in movie, wrong year (only off by 1y) in other result",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 1999},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						{Name: "the matrox", Year: 1999},
						{Name: "the matrix", Year: 2000},
					},
				},
			},
			want:    model.ExternalApiResponse{Name: "the matrix", Year: 2000},
			wantErr: false,
		},
		// --- Threshold boundary ---
		{
			name: "result just below threshold returns error",
			args: args{
				query: model.VideoMetadata{Title: "the matrix", Year: 0},
				resultsByProvider: map[string][]model.ExternalApiResponse{
					"providerA": {
						// a name dissimilar enough to score <= 0.75
						{Name: "teh matrixx", Year: 0}, //nolint:misspell // deliberate typo, test input
					},
				},
			},
			want:    model.ExternalApiResponse{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := matchExternalApiResponse(tt.args.query, tt.args.resultsByProvider)
			if (err != nil) != tt.wantErr {
				t.Errorf("pickBestResult() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("pickBestResult() got = %v, want %v", got, tt.want)
			}
		})
	}
}

package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/soerenschneider/barnacle/internal/model"
)

// A search that keeps getting 401 although the token was just refreshed used to return no results and no error,
// which made Search dereference a nil response.
func TestTvdbClient_SearchUnauthorizedAfterRefresh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			_, _ = w.Write([]byte(`{"status":"success","data":{"token":"fresh"}}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	client, err := NewTvdbClient("key", "stale", "", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	client.base = srv.URL

	results, err := client.Search(t.Context(), model.VideoMetadata{Title: "Scream"})
	if !errors.Is(err, model.ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed, got %v", err)
	}
	if results != nil {
		t.Fatalf("expected no results, got %v", results)
	}
}

func TestNewTvdbClient_trimsTokenFile(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	client, err := NewTvdbClient("key", "", tokenFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := client.token(); got != "secret" {
		t.Errorf("token = %q, want %q", got, "secret")
	}
}

// Run with -race: searches running while the token is refreshed must not race on it.
func TestTvdbClient_SearchConcurrently(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/login":
			_, _ = w.Write([]byte(`{"status":"success","data":{"token":"fresh"}}`))
		case r.Header.Get("Authorization") != "Bearer fresh":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			_, _ = w.Write([]byte(`{"status":"success","data":[]}`))
		}
	}))
	t.Cleanup(srv.Close)

	client, err := NewTvdbClient("key", "", "", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	client.base = srv.URL

	cached, err := NewCachedProvider(client)
	if err != nil {
		t.Fatal(err)
	}

	errs := make(chan error, 8)
	for i := range cap(errs) {
		go func() {
			_, searchErr := cached.Search(t.Context(), model.VideoMetadata{Title: "Scream", Year: 1996 + i%2})
			errs <- searchErr
		}()
	}
	for range cap(errs) {
		if searchErr := <-errs; searchErr != nil {
			t.Error(searchErr)
		}
	}
}

package web_search

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func httpResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestDuckDuckGoSearchEmptyResultsAndErrors(t *testing.T) {
	t.Parallel()

	t.Run("zero results from both HTML and API returns empty slice without error", func(t *testing.T) {
		p := &DuckDuckGoProvider{
			client: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.URL.Host == "html.duckduckgo.com" {
						return httpResponse(http.StatusOK, "<html><body></body></html>"), nil
					}
					return httpResponse(http.StatusOK, "{}"), nil
				}),
			},
		}
		results, err := p.Search(context.Background(), types.WebSearchRequest{Query: "nonexistent-term"})
		if err != nil {
			t.Fatalf("expected nil error on legitimate empty results, got: %v", err)
		}
		if len(results) != 0 {
			t.Fatalf("expected 0 results, got %d", len(results))
		}
	})

	t.Run("HTML error with empty API returns HTML error", func(t *testing.T) {
		p := &DuckDuckGoProvider{
			client: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.URL.Host == "html.duckduckgo.com" {
						return httpResponse(http.StatusBadGateway, "bad gateway"), nil
					}
					return httpResponse(http.StatusOK, "{}"), nil
				}),
			},
		}
		_, err := p.Search(context.Background(), types.WebSearchRequest{Query: "q"})
		if err == nil || !strings.Contains(err.Error(), "duckduckgo HTML search failed") {
			t.Fatalf("expected HTML search error, got: %v", err)
		}
	})

	t.Run("empty HTML with API error returns API error", func(t *testing.T) {
		p := &DuckDuckGoProvider{
			client: &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.URL.Host == "html.duckduckgo.com" {
						return httpResponse(http.StatusOK, "<html><body></body></html>"), nil
					}
					return httpResponse(http.StatusInternalServerError, "server error"), nil
				}),
			},
		}
		_, err := p.Search(context.Background(), types.WebSearchRequest{Query: "q"})
		if err == nil || !strings.Contains(err.Error(), "duckduckgo API search failed") {
			t.Fatalf("expected API search error, got: %v", err)
		}
	})
}

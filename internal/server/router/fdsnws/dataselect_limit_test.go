package fdsnws

import (
	"context"
	"errors"
	"net/http"
	"testing"

	fdsnwsgo "github.com/bclswl0827/fdsnws-go"
)

func TestDataSelectConcurrencyLimit(t *testing.T) {
	var limit dataSelectLimit
	var releases []func()
	for range maxConcurrentDataSelect {
		release, err := limit.acquire(context.Background())
		if err != nil {
			t.Fatalf("acquire() failed before limit: %v", err)
		}
		releases = append(releases, release)
	}

	_, err := limit.acquire(context.Background())
	var httpErr *fdsnwsgo.HTTPError
	if !errors.As(err, &httpErr) || httpErr.Status != http.StatusServiceUnavailable {
		t.Fatalf("saturated acquire() err = %v, want HTTP 503", err)
	}

	for _, release := range releases {
		release()
	}

	release, err := limit.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire() after release failed: %v", err)
	}
	release()
}

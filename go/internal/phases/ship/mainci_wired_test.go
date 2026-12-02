package ship

import (
	"context"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciwatch"
)

func TestMainCIWired(t *testing.T) {
	t.Parallel()
	if New(Config{}).MainCIWired() {
		t.Fatal("no MainCI configured must report unwired")
	}
	f := func(context.Context, string) (ciwatch.RunStatus, error) { return ciwatch.RunStatus{}, nil }
	if !New(Config{MainCI: f}).MainCIWired() {
		t.Fatal("a configured MainCI must report wired")
	}
}

func TestMainCIFetcherReturnsTheConfiguredFetcher(t *testing.T) {
	t.Parallel()
	if New(Config{}).MainCIFetcher() != nil {
		t.Fatal("no MainCI configured must give a nil fetcher")
	}
	f := func(context.Context, string) (ciwatch.RunStatus, error) { return ciwatch.RunStatus{RunID: 7}, nil }
	got, err := New(Config{MainCI: f}).MainCIFetcher()(context.Background(), "abc")
	if err != nil || got.RunID != 7 {
		t.Fatalf("fetcher gave RunID %d, %v; want 7", got.RunID, err)
	}
}

package brief

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/mosaseka/Discord_ComputerNewsBot/internal/config"
	"github.com/mosaseka/Discord_ComputerNewsBot/internal/httpclient"
	"github.com/mosaseka/Discord_ComputerNewsBot/internal/security"
	"github.com/mosaseka/Discord_ComputerNewsBot/internal/storage"
)

type fakeNewsPlanner func(context.Context, time.Time, time.Time) ([]string, error)

func (f fakeNewsPlanner) NewsQueries(ctx context.Context, since, now time.Time) ([]string, error) {
	return f(ctx, since, now)
}

func TestWebDiscoveryAddsOnlySafeRecentCandidates(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC)
	store, err := storage.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	client, err := httpclient.New(httpclient.DefaultConfig(), security.NewPolicy(briefResolver(func(_ context.Context, host string) ([]net.IPAddr, error) {
		if host != "news.test" {
			t.Errorf("unexpected DNS lookup for %q", host)
			return nil, errors.New("unexpected host")
		}
		return []net.IPAddr{{IP: net.ParseIP("1.1.1.1")}}, nil
	}), localDialer{address: "127.0.0.1:0"}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.CloseIdleConnections)
	plans, searches := 0, 0
	pub := &fakePublisher{}
	service := Service{
		Config: config.Config{GeminiDiscoveryEnabled: true, TavilyAPIKey: "test", ArticleFetchEnabled: true},
		HTTP:   client, Store: store, Now: func() time.Time { return now }, Publisher: pub,
		NewsPlanner: fakeNewsPlanner(func(_ context.Context, since, until time.Time) ([]string, error) {
			plans++
			if until.Sub(since) != 168*time.Hour {
				t.Error("expected a seven-day search")
			}
			return []string{"Go リリース", "Rust 更新"}, nil
		}),
		WebSearch: func(_ context.Context, _ string, body []byte) ([]byte, error) {
			searches++
			var request map[string]any
			if json.Unmarshal(body, &request) != nil || request["search_depth"] != "basic" || request["max_results"] != float64(5) ||
				request["include_raw_content"] != false || request["auto_parameters"] != false {
				t.Fatal("unexpected Tavily request")
			}
			if request["query"] == "Rust 更新" {
				return nil, errors.New("simulated HTTP 429")
			}
			return []byte(`{"results":[
				{"title":"Goコンパイラの新リリース","url":"https://news.test/go","content":"Goコンパイラに診断機能が追加されました。","published_date":"2026-11-24"},
				{"title":"Goコンパイラの新リリース","url":"https://news.test/go","published_date":"2026-11-24"},
				{"title":"公開日不明","url":"https://news.test/undated"},
				{"title":"古い記事","url":"https://news.test/stale","published_date":"2026-10-24"},
				{"title":"内部URL","url":"https://127.0.0.1/go","published_date":"2026-11-24"}
			]}`), nil
		},
	}
	result, err := service.Run(ctx, Request{Type: RunManual, ChannelID: "channel"})
	if err != nil || plans != 1 || searches != 2 || result.PostedCount != 1 || !result.DiscoveryFailed || result.DiscoveredCount != 2 {
		t.Fatalf("plans=%d searches=%d discovered=%d posted=%d err=%v", plans, searches, result.DiscoveredCount, result.PostedCount, err)
	}
	if result.Items[0].Article.HasFetchedBody || result.Items[0].Article.Source.IsOfficial ||
		!strings.Contains(FormatText(result), "発見経路: Web検索") {
		t.Fatal("unexpected web article display or enrichment")
	}
	retry, err := service.Run(ctx, Request{Type: RunPreview, ChannelID: "channel", DryRun: true})
	if err != nil || retry.SelectedCount != 0 || pub.calls != 1 {
		t.Fatalf("notification history did not suppress the web article: selected=%d err=%v", retry.SelectedCount, err)
	}
}

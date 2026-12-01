package brief

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/mosaseka/Discord_ComputerNewsBot/internal/article"
	"github.com/mosaseka/Discord_ComputerNewsBot/internal/textutil"
)

type newsQueryPlanner interface {
	NewsQueries(context.Context, time.Time, time.Time) ([]string, error)
}

type tavilySearch func(context.Context, string, []byte) ([]byte, error)

func (s *Service) discover(ctx context.Context, now time.Time) ([]article.Article, error) {
	if s.NewsPlanner == nil || s.WebSearch == nil || s.HTTP == nil || s.Config.TavilyAPIKey == "" {
		return nil, errors.New("Gemini web discovery credentials or client missing")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	since := now.Add(-168 * time.Hour)
	queries, err := s.NewsPlanner.NewsQueries(ctx, since, now)
	if err != nil {
		return nil, err
	}
	var articles []article.Article
	var joined error
	for _, query := range queries[:min(3, len(queries))] {
		items, searchErr := s.searchWeb(ctx, query, since, now)
		articles = append(articles, items...)
		joined = errors.Join(joined, searchErr)
		if ctx.Err() != nil {
			break
		}
	}
	return articles, joined
}

func (s *Service) searchWeb(ctx context.Context, query string, since, now time.Time) ([]article.Article, error) {
	request, err := json.Marshal(map[string]any{
		"query": query, "search_depth": "basic", "max_results": 5,
		"topic": "general", "language": "ja", "filter_by_language": true,
		"start_date": since.UTC().Format(time.DateOnly), "end_date": now.UTC().AddDate(0, 0, 1).Format(time.DateOnly),
		"include_published_date": true, "filter_by_published_date": true,
		"include_answer": false, "include_raw_content": false, "auto_parameters": false,
	})
	if err != nil {
		return nil, errors.New("encode Tavily search")
	}
	body, err := s.WebSearch(ctx, s.Config.TavilyAPIKey, request)
	if err != nil {
		return nil, err
	}
	var response struct {
		Results []struct {
			Title     string `json:"title"`
			URL       string `json:"url"`
			Excerpt   string `json:"content"`
			Published string `json:"published_date"`
		} `json:"results"`
	}
	if json.Unmarshal(body, &response) != nil || response.Results == nil {
		return nil, errors.New("invalid Tavily response")
	}
	var out []article.Article
	for _, result := range response.Results[:min(5, len(response.Results))] {
		published := webPublicationDate(result.Published)
		title := textutil.TruncateGraphemes(textutil.CollapseWhitespace(textutil.StripHTML(result.Title)), 256)
		if title == "" || published.IsZero() || published.Before(since) || published.After(now) || len(result.URL) > 2048 {
			continue
		}
		safeURL := s.safeOutputURL(ctx, result.URL, true, false)
		if safeURL == "" {
			continue
		}
		u, err := url.Parse(safeURL)
		if err != nil {
			continue
		}
		// Search results may be displayed after public URL validation, but only
		// enabled feed origins are eligible for direct HTML enrichment.
		source := article.Source{Name: u.Hostname(), Language: "ja"}
		for _, feed := range s.Feeds {
			feedURL, err := url.Parse(feed.URL)
			if feed.Enabled && err == nil && strings.EqualFold(feedURL.Scheme, u.Scheme) && strings.EqualFold(feedURL.Host, u.Host) {
				if source.URL == "" || feed.Weight > source.Weight {
					source = article.Source{Name: feed.Name, URL: feed.URL, Weight: feed.Weight, Language: feed.Language, Category: feed.Category, IsOfficial: feed.IsOfficial}
				}
			}
		}
		excerpt := textutil.TruncateGraphemes(textutil.CollapseWhitespace(result.Excerpt), 600)
		out = append(out, article.Article{Title: title, URL: safeURL, PublishedAt: &published,
			Description: excerpt, Source: source, WebSearch: true})
	}
	return out, nil
}

func webPublicationDate(raw string) time.Time {
	for _, layout := range []string{time.RFC1123, time.RFC1123Z, time.RFC3339, time.DateOnly} {
		if date, err := time.Parse(layout, raw); err == nil {
			return date
		}
	}
	return time.Time{}
}

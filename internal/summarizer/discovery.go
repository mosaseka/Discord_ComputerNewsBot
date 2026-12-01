package summarizer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

func (g *Gemini) NewsQueries(ctx context.Context, since, until time.Time) ([]string, error) {
	const config = `{
		"maxOutputTokens": 512,
		"thinkingConfig": {"thinkingLevel": "MINIMAL"},
		"responseFormat": {"text": {"mimeType": "APPLICATION_JSON", "schema": {
			"type": "object",
			"properties": {"queries": {"type": "array", "items": {"type": "string"}, "minItems": 1, "maxItems": 3}},
			"required": ["queries"], "additionalProperties": false
		}}}
	}`
	body, err := g.generateJSON(ctx,
		"日本語のプログラミング技術ニュースの検索語を最大3件作ってください。言語・開発ツール、開発基盤・OSS、セキュリティなど異なる話題について、短い検索語句だけを返してください。URL、日付、検索演算子、記事名の推測は不要です。",
		fmt.Sprintf("対象期間 %s 〜 %s", since.Format(time.DateOnly), until.Format(time.DateOnly)), config)
	if err != nil {
		return nil, err
	}
	var result map[string][]string
	if json.Unmarshal(body, &result) != nil || len(result) != 1 || len(result["queries"]) > 3 {
		return nil, errors.New("invalid Gemini news queries")
	}
	var queries []string
	seen := make(map[string]bool)
	for _, raw := range result["queries"] {
		query := strings.Join(strings.Fields(raw), " ")
		if len(query) > 240 || strings.IndexFunc(query, unicode.IsLetter) < 0 || strings.IndexFunc(query, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune(" -+#", r)
		}) >= 0 {
			return nil, errors.New("invalid Gemini news query")
		}
		key := strings.ToLower(query)
		if !seen[key] {
			seen[key] = true
			queries = append(queries, query)
		}
	}
	if len(queries) == 0 {
		return nil, errors.New("empty Gemini news queries")
	}
	return queries, nil
}

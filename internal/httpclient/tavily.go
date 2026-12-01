package httpclient

import (
	"context"
	"errors"
)

const TavilyEndpoint = "https://api.tavily.com/search"

// SearchTavily sends one bounded search to the fixed Tavily endpoint.
func (c *Client) SearchTavily(ctx context.Context, apiKey string, payload []byte) ([]byte, error) {
	if apiKey == "" {
		return nil, errors.New("Tavily API key is missing")
	}
	return c.postCredentialedJSON(ctx, TavilyEndpoint, "Tavily", "Authorization", "Bearer "+apiKey, payload)
}

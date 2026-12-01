package httpclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
)

const (
	geminiEndpoint         = "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.5-flash-lite:generateContent"
	geminiMaxRequestBytes  = 64 << 10
	geminiMaxResponseBytes = 64 << 10
)

// GenerateGeminiContent posts once to the fixed Gemini endpoint through the
// shared DNS, transport and rate policy. Redirects are refused because the
// request carries both credentials and article text.
func (c *Client) GenerateGeminiContent(ctx context.Context, apiKey string, payload []byte) ([]byte, error) {
	return c.postCredentialedJSON(ctx, geminiEndpoint, "Gemini", "X-Goog-Api-Key", apiKey, payload)
}

func (c *Client) postCredentialedJSON(ctx context.Context, endpoint, service, header, credential string, payload []byte) ([]byte, error) {
	if c == nil || c.http == nil {
		return nil, errors.New(service + " HTTP client is not initialized")
	}
	if credential == "" {
		return nil, errors.New(service + " API key is missing")
	}
	if len(payload) > geminiMaxRequestBytes {
		return nil, errors.New(service + " request exceeds the size limit")
	}
	ctx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
	defer cancel()
	u, err := c.ValidateURL(ctx, endpoint)
	if err != nil {
		return nil, credentialedRequestError(ctx, "validate "+service+" endpoint", err)
	}
	ctx = context.WithValue(ctx, resourceContextKey{}, resourceCredentialedJSON)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("create " + service + " request")
	}
	req.GetBody = nil // Do not replay the POST if a connection fails.
	req.Header.Set(header, credential)
	req.Header.Set("User-Agent", c.config.UserAgent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, credentialedRequestError(ctx, "send "+service+" request", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{URL: endpoint, StatusCode: resp.StatusCode}
	}
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return nil, fmt.Errorf("%s response: %w", service, ErrInvalidMIME)
	}
	if resp.ContentLength > geminiMaxResponseBytes {
		return nil, fmt.Errorf("%s response: %w", service, ErrTooLarge)
	}
	body, err := readLimited(resp.Body, geminiMaxResponseBytes)
	if err != nil {
		if errors.Is(err, ErrTooLarge) {
			return nil, fmt.Errorf("%s response: %w", service, ErrTooLarge)
		}
		return nil, credentialedRequestError(ctx, "read "+service+" response", err)
	}
	return body, nil
}

// The underlying error can include an untrusted response header or redirect
// target. Keep only the context error and the operation name.
func credentialedRequestError(ctx context.Context, operation string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w", operation, ctxErr)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%s: %w", operation, context.DeadlineExceeded)
	}
	return errors.New(operation)
}

package httpclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTavilySearchUsesFixedEndpointAndRejectsRedirect(t *testing.T) {
	calls := 0
	client := newCredentialedTestClient(t, time.Second, "api.tavily.com", func(req *http.Request) (*http.Response, error) {
		calls++
		req.Body.Close()
		if req.URL.String() != TavilyEndpoint || req.Method != http.MethodPost || req.GetBody != nil ||
			req.Header.Get("Authorization") != "Bearer test" || req.Header.Get("X-Goog-Api-Key") != "" {
			t.Error("unexpected Tavily request")
		}
		return &http.Response{StatusCode: 307, Header: http.Header{"Location": {"https://other.test/"}},
			Body: io.NopCloser(strings.NewReader("unused response"))}, nil
	})
	_, err := client.SearchTavily(context.Background(), "test", []byte("{}"))
	var status *StatusError
	if calls != 1 || !errors.As(err, &status) || status.StatusCode != 307 {
		t.Fatalf("requests=%d, err=%v", calls, err)
	}
}

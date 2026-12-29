package providers_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gatemux-dev/gatemux/internal/providers"
	"github.com/gatemux-dev/gatemux/internal/providers/fireworks"
	"github.com/gatemux-dev/gatemux/internal/providers/groq"
	"github.com/gatemux-dev/gatemux/internal/providers/mistral"
	"github.com/gatemux-dev/gatemux/internal/providers/openrouter"
	"github.com/gatemux-dev/gatemux/internal/providers/together"
)

type captureChatRequest struct {
	req *http.Request
}

func (c *captureChatRequest) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	c.req = req
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"chat-1"}`))}, nil
}

func TestOpenAICompatibleWrappers(t *testing.T) {
	// Intercept even the default URLs in memory. Keep this test serial while
	// constructors pick up the test client.
	original := providers.SharedHTTPClient
	t.Cleanup(func() { providers.SharedHTTPClient = original })

	const key = "fixture-key"
	for _, tc := range []struct {
		name, defaultURL string
		embeddings       bool
		newClient        func(string) providers.Provider
	}{
		{"groq", "https://api.groq.com/openai/v1", false, func(u string) providers.Provider { return groq.New(key, u) }},
		{"mistral", "https://api.mistral.ai/v1", true, func(u string) providers.Provider { return mistral.New(key, u) }},
		{"openrouter", "https://openrouter.ai/api/v1", false, func(u string) providers.Provider { return openrouter.New(key, u) }},
		{"together", "https://api.together.xyz/v1", true, func(u string) providers.Provider { return together.New(key, u) }},
		{"fireworks", "https://api.fireworks.ai/inference/v1", true, func(u string) providers.Provider { return fireworks.New(key, u) }},
	} {
		for _, endpoint := range []struct{ name, base, want string }{
			{"default", "", tc.defaultURL},
			{"override", "https://custom.test/proxy/v1/", "https://custom.test/proxy/v1"},
		} {
			t.Run(tc.name+"/"+endpoint.name, func(t *testing.T) {
				transport := &captureChatRequest{}
				providers.SharedHTTPClient = &http.Client{Transport: transport}
				client := tc.newClient(endpoint.base)
				if got := client.Type(); got != tc.name {
					t.Errorf("type = %q, want %q", got, tc.name)
				}
				want := providers.Capabilities{Chat: true, StreamChat: true, Embeddings: tc.embeddings}
				if got := client.Capabilities(); got != want {
					t.Errorf("capabilities = %+v, want %+v", got, want)
				}
				if _, err := client.ChatCompletion(t.Context(), &providers.ChatRequest{Model: "vendor/model"}); err != nil {
					t.Fatal(err)
				}
				req := transport.req
				if req == nil {
					t.Fatal("missing chat request")
				}
				if url := endpoint.want + "/chat/completions"; req.Method != http.MethodPost || req.URL.String() != url {
					t.Errorf("got %s %s, want POST %s", req.Method, req.URL, url)
				}
				if req.Header.Get("Authorization") != "Bearer "+key {
					t.Error("Authorization header does not match the configured key")
				}
			})
		}
	}
}

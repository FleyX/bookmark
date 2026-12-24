package remote

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type failTransport struct{}

func (failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("secret must not be leaked")
}

func TestGitHubFailure(t *testing.T) {
	g := GitHub{ClientID: "id", Secret: "secret", Transport: failTransport{}}
	if _, err := g.Lookup(context.Background(), "code"); err == nil || err.Error() != "GitHub 授权请求失败，请稍后重试" {
		t.Fatal("unexpected exchange failure")
	}
}

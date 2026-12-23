package api_test

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	accounts "github.com/FleyX/bookmark/internal/accounts/service"
	"github.com/FleyX/bookmark/internal/api"
	"github.com/FleyX/bookmark/internal/feedback/domain"
	feedbackhandler "github.com/FleyX/bookmark/internal/feedback/handler"
	feedback "github.com/FleyX/bookmark/internal/feedback/service"
	preferencehandler "github.com/FleyX/bookmark/internal/preferences/handler"
	"github.com/FleyX/bookmark/internal/preferences/repository"
	preferences "github.com/FleyX/bookmark/internal/preferences/service"
	"github.com/jackc/pgx/v5"
)

func initializePreferences(ctx context.Context, tx pgx.Tx, id int64) error {
	return preferences.Initialize(ctx, repository.New(tx), id)
}

type brokenFeedback struct{}

func (brokenFeedback) Insert(context.Context, domain.Feedback) error {
	return errors.New("private feedback error")
}

type brokenEngines struct{ preferences.Store }

func (brokenEngines) Update(context.Context, int64, preferences.Engine) (bool, error) {
	return false, errors.New("private engine error")
}

func TestPreferenceAndFeedbackErrors(t *testing.T) {
	var diagnostics bytes.Buffer
	server := httptest.NewServer(api.API{
		Log:         log.New(&diagnostics, "", 0),
		Accounts:    api.TestAccounts{Token: "web", User: accounts.User{ID: 1}},
		Preferences: preferencehandler.Handler{Service: preferences.New(brokenEngines{}, nil)}.Handle,
		Feedback:    feedbackhandler.Handler{Service: feedback.New(brokenFeedback{})}.Submit,
	})
	defer server.Close()
	c := client{t, server.URL}
	c.call("PUT", "/feedback", `{"type":"bug","content":""}`, "web", -2, "内容不能为空")
	c.call("PUT", "/feedback", `{"type":"bug","content":"x"}`, "web", 0, "服务器异常")
	c.call("POST", "/searchEngine/edit", `{"id":2,"name":"搜索","icon":"icon-a","url":"https://example.invalid/%s"}`, "web", 0, "服务器异常")
	for _, want := range []string{"private feedback error", "private engine error"} {
		if !strings.Contains(diagnostics.String(), want) {
			t.Errorf("missing diagnostic %q", want)
		}
	}
}

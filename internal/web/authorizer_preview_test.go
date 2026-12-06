package web_test

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/aserto-dev/go-topaz-ui/internal/web"
	"github.com/aserto-dev/go-topaz-ui/internal/web/backend"
)

// TestAuthorizerEvaluatorPreview is a Go regression test for POST /ui/authorizer/evaluator/preview.
// It sends draft values for Resource Contxt, Query, and Input,
// then checks that the response contains those values in the Request pane, preserves the selected Curl format.
func TestAuthorizerEvaluatorPreview(t *testing.T) {
	mux := web.NewWebMux(&backend.Client{})
	form := url.Values{
		"operation":        {"QUERY"},
		"resource_context": {`{"id":"draft-object"}`},
		"query":            {"x = data; y = input"},
		"input":            {`{"foo":"bar"}`},
		"copy_tool":        {"curl"},
		"run":              {"1"},
	}
	previewPath := authorizerEvaluatorPath + "/preview"
	rec := serveConsoleRequest(mux, http.MethodPost, previewPath, "#authorizer-request", form.Encode())
	if rec.Code != http.StatusOK {
		t.Fatalf("preview returned %d: %s", rec.Code, rec.Body.String())
	}

	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		`>"draft-object"</span>`,
		`>"x = data; y = input"</span>`,
		`>"{\"foo\":\"bar\"}"</span>`,
		`name="copy_tool" value="curl"`,
		`data-copy-command disabled`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("preview missing %q", want)
		}
	}
	if strings.Contains(body, "<form") || strings.Contains(body, ">Output</header>") {
		t.Error("preview included content outside the Request pane")
	}
}

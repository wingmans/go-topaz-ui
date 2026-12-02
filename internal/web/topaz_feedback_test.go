package web_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aserto-dev/go-topaz-ui/internal/web"
	"github.com/aserto-dev/go-topaz-ui/internal/web/backend"
	"github.com/aserto-dev/go-topaz-ui/internal/web/domain"
	"github.com/aserto-dev/go-topaz-ui/internal/web/timeouts"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

/////////
// sends HTTP requests through the real Go routes and templates using httptest.
// The Directory and Authorizer fakes run in the test process.
// They can return data, report a gRPC error, or wait for Go to cancel their context.
// runs without access to Topaz.

const (
	authorizerEvaluatorPath = "/ui/authorizer/evaluator"
	directoryObjectsPath    = "/ui/directory/objects"
	directoryRelationsPath  = "/ui/directory/relations"
)

// FeedbackDirectory is a fake implementation of the Directory interface for testing feedback scenarios.
type feedbackDirectory struct {
	domain.DirectoryReader
	domain.DirectoryWriter

	manifestDeadline time.Time
	relations        func(context.Context) error
	readManifest     func(context.Context) error
	setObject        func(context.Context) error
}

func (d *feedbackDirectory) GetManifest(ctx context.Context) (*domain.DirectoryManifest, error) {
	d.manifestDeadline, _ = ctx.Deadline()
	if d.readManifest != nil {
		if err := d.readManifest(ctx); err != nil {
			return nil, err
		}
	}

	return &domain.DirectoryManifest{"types": map[string]any{"doc": map[string]any{}}}, nil
}

func (d *feedbackDirectory) GetRelations(ctx context.Context, _, _, _, _, _, _, _ string) (*domain.DirectoryRelationsResponse, error) {
	return &domain.DirectoryRelationsResponse{}, d.relations(ctx)
}

func (d *feedbackDirectory) SetObject(ctx context.Context, _, _, _ string) error {
	return d.setObject(ctx)
}

// FeedbackAuthorizer is a fake implementation of the Authorizer interface for testing feedback scenarios.
type feedbackAuthorizer struct {
	domain.Authorizer

	deadline time.Time
	err      error
	runErr   error
}

func (a *feedbackAuthorizer) ListPolicies(ctx context.Context) (*domain.AuthorizerListPoliciesResponse, error) {
	a.deadline, _ = ctx.Deadline()

	return &domain.AuthorizerListPoliciesResponse{}, a.err
}

func (a *feedbackAuthorizer) Query(context.Context, domain.AuthorizerQueryRequest) (*domain.AuthorizerQueryResponse, error) {
	result := map[string]any{"allowed": false}

	return &domain.AuthorizerQueryResponse{Response: &result}, a.runErr
}

// Standalone and embedded routes both apply the shared Topaz timeout.
// A wrapped gRPC Unavailable becomes HTTP 503.
// The next request returns the normal page once the fake recovers.
func TestTopazFeedbackInBothServerModes(t *testing.T) {
	embeddedMux := func(client *backend.Client) *http.ServeMux {
		mux := http.NewServeMux()
		if err := web.RegisterHandlersWithClient(mux, client); err != nil {
			t.Fatal(err)
		}

		return mux
	}

	for name, buildMux := range map[string]func(*backend.Client) *http.ServeMux{
		"standalone": web.NewWebMux,
		"embedded":   embeddedMux,
	} {
		t.Run(name, func(t *testing.T) {
			authorizer := &feedbackAuthorizer{err: wrappedTopazUnavailable()}
			mux := buildMux(&backend.Client{Authorizer: authorizer})
			started := time.Now()
			rec := serveConsoleRequest(mux, http.MethodGet, web.AuthorizerModulesPath, "#workspace", "")
			assertOutageFragment(t, rec, http.StatusServiceUnavailable, "#app-feedback", "Topaz is unavailable.")

			earliest := started.Add(timeouts.TopazRequest)

			latest := time.Now().Add(timeouts.TopazRequest)
			if authorizer.deadline.Before(earliest) || authorizer.deadline.After(latest) {
				t.Fatalf("unexpected deadline %v", authorizer.deadline)
			}

			authorizer.err = nil

			rec = serveConsoleRequest(mux, http.MethodGet, web.AuthorizerModulesPath, "#workspace", "")
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No modules found.") || rec.Header().Get("Hx-Retarget") != "" {
				t.Fatalf("unexpected recovery response %d with headers %v", rec.Code, rec.Header())
			}
		})
	}
}

// A pagination request reads the manifest, then fetches relations.
// Both calls share the same deadline.
// The second call waits until the 15 ms test deadline expires, and Go can still render
// the 504 message because the HTTP rendering context stays alive.
func TestTopazDeadlineKeepsRenderingContextAlive(t *testing.T) {
	directory := &feedbackDirectory{}
	directory.relations = func(ctx context.Context) error {
		if deadline, ok := ctx.Deadline(); !ok || deadline != directory.manifestDeadline {
			t.Fatalf("relations deadline %v differs from manifest deadline %v", deadline, directory.manifestDeadline)
		}

		<-ctx.Done()

		return fmt.Errorf("fetch relations: %w", ctx.Err())
	}

	mux := http.NewServeMux()
	web.RegisterHandlersWithTimeout(mux, &backend.Client{DirectoryReader: directory}, 15*time.Millisecond)
	rec := serveConsoleRequest(mux, http.MethodGet, directoryRelationsPath+"?page_token=next", "#paging-row", "")
	assertOutageFragment(t, rec, http.StatusGatewayTimeout, "#app-feedback", "Topaz took too long to respond.")
}

// A direct load or an HTMX back/forward restore gets a full HTML page with the timeout message and a Refresh button.
func TestTopazOutageFullPageAndHistory(t *testing.T) {
	mux := web.NewWebMux(&backend.Client{Authorizer: &feedbackAuthorizer{
		err: status.Error(codes.DeadlineExceeded, "upstream details"),
	}})
	browserTimeoutMeta := fmt.Sprintf(`<meta name="app-request-timeout" content="%d">`, timeouts.BrowserRequest.Milliseconds())

	for _, history := range []bool{false, true} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, web.AuthorizerModulesPath, nil)
		if history {
			req.Header.Set("Hx-Request", "true")
			req.Header.Set("Hx-History-Restore-Request", "true")
		}

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusGatewayTimeout || rec.Header().Get("Hx-Retarget") != "" {
			t.Fatalf("history=%t got status %d with headers %v", history, rec.Code, rec.Header())
		}

		for _, want := range []string{
			"<!doctype html>",
			`id="app-feedback"`,
			`id="refresh-button"`,
			"Topaz took too long to respond.",
			browserTimeoutMeta,
		} {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("history=%t response missing %q", history, want)
			}
		}
	}
}

// A Topaz outage goes to shared feedback.
// A completed query with allowed: false appears as a normal result.
// An invalid query keeps its inline error.
func TestTopazOutageDuringEvaluatorRun(t *testing.T) {
	const query = "?operation=QUERY&identity_type=IDENTITY_TYPE_NONE&query=x%20%3D%20data&run=1"

	authorizer := &feedbackAuthorizer{runErr: wrappedTopazUnavailable()}
	mux := web.NewWebMux(&backend.Client{Authorizer: authorizer})
	rec := serveConsoleRequest(mux, http.MethodGet, authorizerEvaluatorPath+query, "#content", "")
	assertOutageFragment(t, rec, http.StatusServiceUnavailable, "#app-feedback", "Topaz is unavailable.")

	authorizer.runErr = nil

	rec = serveConsoleRequest(mux, http.MethodGet, authorizerEvaluatorPath+query, "#content", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "allowed") || !strings.Contains(rec.Body.String(), "false") {
		t.Fatalf("successful denial was not rendered as a result, status %d", rec.Code)
	}

	authorizer.runErr = status.Error(codes.InvalidArgument, "invalid query")

	rec = serveConsoleRequest(mux, http.MethodGet, authorizerEvaluatorPath+query, "#content", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "invalid query") || rec.Header().Get("Hx-Retarget") != "" {
		t.Fatalf("query validation was not rendered inline, status %d", rec.Code)
	}
}

// If the write returns Unavailable, the dialog says the change may have gone through.
// If the write succeeds and the subsequent read fails, the dialog says the change succeeded.
func TestTopazFeedbackDistinguishesObjectWriteOutcomes(t *testing.T) {
	for _, committed := range []bool{false, true} {
		t.Run(fmt.Sprintf("committed=%t", committed), func(t *testing.T) {
			directory := &feedbackDirectory{}
			directory.setObject = func(context.Context) error {
				if committed {
					directory.readManifest = func(context.Context) error { return wrappedTopazUnavailable() }

					return nil
				}

				return wrappedTopazUnavailable()
			}
			mux := web.NewWebMux(&backend.Client{DirectoryReader: directory, DirectoryWriter: directory})
			rec := serveConsoleRequest(mux, http.MethodPost, directoryObjectsPath, "#content", "object_type=doc&object_id=one")
			assertOutageFragment(t, rec, http.StatusServiceUnavailable, "#objects-create-dialog-feedback", "Topaz is unavailable.")

			want := "The change may have gone through."
			if committed {
				want = "The change succeeded."
			}

			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("response missing %q", want)
			}
		})
	}
}

// serveConsoleRequest simulates an HTTP request to the console with the given parameters and returns the response recorder.
func serveConsoleRequest(mux http.Handler, method, path, target, form string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(form))
	req.Header.Set("Hx-Request", "true")
	req.Header.Set("Hx-Target", target)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	return rec
}

// assertOutageFragment checks that the response contains the expected outage feedback fragment.
func assertOutageFragment(t *testing.T, rec *httptest.ResponseRecorder, code int, target, message string) {
	t.Helper()

	// Inspect that the response has the expected status code and headers for an outage fragment.
	if rec.Code != code || rec.Header().Get("Hx-Retarget") != target ||
		rec.Header().Get("Hx-Reswap") != "innerHTML" || rec.Header().Get("Hx-Push-Url") != "false" {
		t.Errorf("got status %d and headers %v, want status %d and feedback retarget %s", rec.Code, rec.Header(), code, target)
	}

	// Check that the response body contains the expected message and does not include full HTML or upstream details.
	body := rec.Body.String()
	if !strings.Contains(body, message) || strings.Contains(body, "<!doctype html>") || strings.Contains(body, "upstream details") {
		t.Errorf("unexpected feedback fragment %q", body)
	}
}

func wrappedTopazUnavailable() error {
	return fmt.Errorf("backend RPC: %w", status.Error(codes.Unavailable, "upstream details"))
}

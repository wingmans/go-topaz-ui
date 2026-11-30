package render

import (
	"context"
	"errors"
	"net/http"

	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/base"
	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/partials"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type WriteOutcome uint8

const (
	ReadOnly WriteOutcome = iota
	WriteUnconfirmed
	WriteCompleted
)

// TopazFailure renders shared feedback for an outage or a failed reload after a
// confirmed write. Other errors stay with the calling screen.
func TopazFailure(w http.ResponseWriter, r *http.Request, err error, section, active, feedbackTarget string, outcome WriteOutcome) bool {
	code := status.Code(err)
	switch {
	case errors.Is(err, context.DeadlineExceeded) || code == codes.DeadlineExceeded:
		renderTopazFailure(w, r, http.StatusGatewayTimeout, "Topaz took too long to respond.", section, active, feedbackTarget, outcome)
	case code == codes.Unavailable:
		renderTopazFailure(w, r, http.StatusServiceUnavailable, "Topaz is unavailable.", section, active, feedbackTarget, outcome)
	case err != nil && outcome == WriteCompleted:
		renderTopazFailure(w, r, http.StatusInternalServerError, "Couldn’t reload the page.", section, active, feedbackTarget, outcome)
	default:
		return false
	}

	return true
}

func renderTopazFailure(w http.ResponseWriter, r *http.Request, code int, title, section, active, feedbackTarget string, outcome WriteOutcome) {
	detail := ""

	switch outcome {
	case WriteUnconfirmed:
		detail = partials.UnconfirmedWriteDetail
	case WriteCompleted:
		detail = "The change succeeded. Refresh to see the current state."
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "HX-Request, HX-History-Restore-Request")

	if isHTMXUpdate(r) {
		if feedbackTarget == "" {
			feedbackTarget = "#app-feedback"
		}

		if detail == "" {
			detail = partials.StaleUpdateDetail
		}

		w.Header().Set("Hx-Retarget", feedbackTarget)
		w.Header().Set("Hx-Reswap", "innerHTML")
		w.Header().Set("Hx-Push-Url", "false")
		w.Header().Del("Hx-Replace-Url")
		renderStatus(w, r, code, partials.FeedbackMessage(title, detail))

		return
	}

	refreshURL := *r.URL
	if query := refreshURL.Query(); query.Has("page_token") {
		query.Del("page_token")
		refreshURL.RawQuery = query.Encode()
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		refreshURL.RawQuery = ""
	}

	toolbar := base.SectionActions(refreshURL.RequestURI(), "#content")
	content := partials.PageError(title, detail)
	workspace := base.DirectoryWorkspace(active, content, toolbar)

	if section == "authorizer" {
		workspace = base.AuthorizerWorkspace(active, content, toolbar)
	}

	renderStatus(w, r, code, base.IndexPage(section, ConfiguredTheme(), workspace))
}

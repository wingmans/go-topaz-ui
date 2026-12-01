package render

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/base"

	"github.com/a-h/templ"
)

// Render writes a templ component as an HTML response.
func Render(w http.ResponseWriter, r *http.Request, component templ.Component) {
	renderStatus(w, r, http.StatusOK, component)
}

func renderStatus(w http.ResponseWriter, r *http.Request, status int, component templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if status != http.StatusOK {
		w.WriteHeader(status)
	}

	if err := component.Render(r.Context(), w); err != nil {
		http.Error(w, fmt.Sprintf("render page: %v", err), http.StatusInternalServerError)
	}
}

type PageRenderMode uint8

const (
	PageRenderFull PageRenderMode = iota
	PageRenderWorkspace
	PageRenderContent
)

// SectionPage owns the response contract shared by every console section:
// full requests receive the document, top-level navigation receives the
// workspace, and in-section navigation receives the content plus its toolbar
// out-of-band update.
func SectionPage(
	w http.ResponseWriter,
	r *http.Request,
	section string,
	workspace templ.Component,
	content templ.Component,
	toolbar templ.Component,
) {
	switch PageRenderModeFor(r) {
	case PageRenderWorkspace:
		Render(w, r, workspace)
	case PageRenderContent:
		Render(w, r, base.ContentUpdate(toolbar, content))
	default:
		Render(w, r, base.IndexPage(section, ConfiguredTheme(), workspace))
	}
}

// PageRenderModeFor determines the rendering mode for the current request
// based on the Hx-Request and Hx-Target headers.
func PageRenderModeFor(r *http.Request) PageRenderMode {
	switch HTMXTargetID(r) {
	case "workspace":
		return PageRenderWorkspace
	case "content":
		return PageRenderContent
	default:
		return PageRenderFull
	}
}

// HTMXTargetID returns the target ID for an update outside history restoration.
func HTMXTargetID(r *http.Request) string {
	if !isHTMXUpdate(r) {
		return ""
	}

	target := r.Header.Get("Hx-Target")
	if _, id, ok := strings.Cut(target, "#"); ok {
		return id
	}

	return target
}

// isHTMXUpdate determines if the current request is an HTMX update request.
func isHTMXUpdate(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Hx-Request"), "true") &&
		!strings.EqualFold(r.Header.Get("Hx-History-Restore-Request"), "true")
}

func ConfiguredTheme() string {
	if strings.EqualFold(os.Getenv("PLANBEE_THEME"), "light") {
		return "light"
	}

	return "dark"
}

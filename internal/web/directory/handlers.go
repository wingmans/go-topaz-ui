package directory

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/aserto-dev/go-topaz-ui/internal/web/backend"
	"github.com/aserto-dev/go-topaz-ui/internal/web/domain"
	"github.com/aserto-dev/go-topaz-ui/internal/web/render"
	"github.com/aserto-dev/go-topaz-ui/internal/web/requestcommand"
	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/base"
	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/partials"

	graphmodel "github.com/aserto-dev/go-topaz-ui/internal/graphviewer"
	directorypages "github.com/aserto-dev/go-topaz-ui/internal/web/templates/pages/directory"
	evaluatorpages "github.com/aserto-dev/go-topaz-ui/internal/web/templates/pages/directory/evaluator"

	"github.com/a-h/templ"
	"go.yaml.in/yaml/v3"
)

const (
	directoryDangerPath    = "/ui/directory/danger"
	directoryObjectsPath   = partials.ObjectsPath
	directoryRelationsPath = "/ui/directory/relations"
)

type Handler struct {
	reader domain.DirectoryReader
	writer domain.DirectoryWriter
}

func NewHandler(reader domain.DirectoryReader, writer domain.DirectoryWriter) Handler {
	return Handler{reader: reader, writer: writer}
}

// Model handles the directory model route. this is the actual directory-model request.
func (h Handler) Model(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		h.modelSave(w, r)

		return
	}

	h.modelView(w, r, render.ReadOnly)
}

// Evaluator handles the directory evaluator route.
func (h Handler) Evaluator(w http.ResponseWriter, r *http.Request) {
	manifest, err := h.reader.GetManifest(backend.RequestContext(r))
	if err != nil {
		if !render.TopazFailure(w, r, err, "directory", "evaluator", "", render.ReadOnly) {
			h.renderContent(w, r, "evaluator", evaluatorpages.EvaluatorError(err.Error()), base.SectionActions(r.URL.RequestURI(), "#content"))
		}

		return
	}

	view, commands, err := h.newEvaluatorView(r, manifest)
	if render.TopazFailure(w, r, err, "directory", "evaluator", "", render.ReadOnly) {
		return
	}

	if err != nil && view.Error == "" {
		view = emptyDirectoryEvaluatorView(r)
		view.Error = err.Error()
	}

	content := evaluatorpages.EvaluatorPage(view, commands, r.URL.Query().Get(requestcommand.ToolField))
	h.renderContent(w, r, "evaluator", content, base.SectionActions(r.URL.RequestURI(), "#content"))
}

func (h Handler) DangerZone(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodDelete {
		if err := h.writer.DeleteManifest(backend.RequestContext(r)); err != nil {
			if render.TopazFailure(w, r, err, "directory", "danger", "#delete-directory-dialog-feedback", render.WriteUnconfirmed) {
				return
			}

			h.renderContent(
				w, r, "danger", directorypages.DangerZonePage(directoryDangerPath, "", err.Error()),
				base.SectionActions(directoryDangerPath, "#content"),
			)

			return
		}

		h.renderContent(
			w, r, "danger", directorypages.DangerZonePage(directoryDangerPath, "Directory deleted successfully.", ""),
			base.SectionActions(directoryDangerPath, "#content"),
		)

		return
	}

	h.renderContent(w, r, "danger", directorypages.DangerZonePage(directoryDangerPath, "", ""), base.SectionActions(directoryDangerPath, "#content"))
}

func (h Handler) modelView(w http.ResponseWriter, r *http.Request, outcome render.WriteOutcome) {
	ctx := backend.RequestContext(r)

	document, err := h.reader.GetManifestDocument(ctx)
	if err != nil {
		h.renderModelLoadError(w, r, err, outcome)

		return
	}

	model, err := h.fetchGraphModel(ctx)
	if err != nil {
		h.renderModelLoadError(w, r, err, outcome)

		return
	}

	graph, err := graphmodel.Build(model)
	if err != nil {
		h.renderModelLoadError(w, r, err, outcome)

		return
	}

	view := graphmodel.NewView(graph, graphmodel.Options{Variant: graphmodel.VariantFullPage, Key: "directory-model"})
	editing := r.URL.Query().Get("edit") == "1"
	h.renderContent(w, r, "model", directorypages.ModelDetail(document.RawYAML, view, "", editing), base.ModelSectionActions(r.URL.RequestURI()))
}

func (h Handler) renderModelLoadError(w http.ResponseWriter, r *http.Request, err error, outcome render.WriteOutcome) {
	if !render.TopazFailure(w, r, err, "directory", "model", "", outcome) {
		h.renderContent(w, r, "model", directorypages.ModelError(err.Error()), base.ModelSectionActions(r.URL.RequestURI()))
	}
}

func (h Handler) modelSave(w http.ResponseWriter, r *http.Request) {
	rawYAML := r.FormValue("manifest")

	var manifest domain.DirectoryManifest

	if strings.TrimSpace(rawYAML) == "" {
		h.renderContent(w, r, "model", directorypages.ModelEditor(rawYAML, "Manifest cannot be empty."), base.ModelSectionActions(r.URL.RequestURI()))

		return
	}

	if err := yaml.Unmarshal([]byte(rawYAML), &manifest); err != nil {
		h.renderContent(w, r,
			"model",
			directorypages.ModelEditor(rawYAML, fmt.Sprintf("Invalid YAML: %v", err)),
			base.ModelSectionActions(r.URL.RequestURI()))

		return
	}

	if err := h.writer.SetManifest(backend.RequestContext(r), rawYAML); err != nil {
		if !render.TopazFailure(w, r, err, "directory", "model", "", render.WriteUnconfirmed) {
			h.renderContent(w, r, "model", directorypages.ModelEditor(rawYAML, err.Error()), base.ModelSectionActions(r.URL.RequestURI()))
		}

		return
	}

	h.modelView(w, r, render.WriteCompleted)
}

// renderContent renders a directory screen with its own toolbar component.
func (h Handler) renderContent(w http.ResponseWriter, r *http.Request, active string, content templ.Component, toolbar templ.Component) {
	render.SectionPage(w, r, "directory", base.DirectoryWorkspace(active, content, toolbar), content, toolbar)
}

package directory

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/aserto-dev/go-topaz-ui/internal/web/backend"
	"github.com/aserto-dev/go-topaz-ui/internal/web/domain"
	"github.com/aserto-dev/go-topaz-ui/internal/web/jsonview"
	"github.com/aserto-dev/go-topaz-ui/internal/web/render"
	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/base"
	objectpages "github.com/aserto-dev/go-topaz-ui/internal/web/templates/pages/directory/objects"
	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/partials"
)

func (h Handler) Objects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.objectsMutation(w, r)

		return
	}

	w.Header().Add("Vary", "HX-Request, HX-Target, HX-History-Restore-Request")

	query := r.URL.Query()
	if render.HTMXTargetID(r) == "objects-detail" {
		h.renderObjectsSelection(w, r, query)

		return
	}

	objectID := query.Get("object_id")
	h.renderObjectsPageWithForm(w, r, query.Get("object_type"), objectID != "", objectID, "", "", "", "", render.ReadOnly)
}

func (h Handler) objectsMutation(w http.ResponseWriter, r *http.Request) {
	parseErr := r.ParseForm()

	method := objectsMutationMethod(r)
	if method == "" {
		http.Error(w, "invalid object action", http.StatusBadRequest)

		return
	}

	objectType, objectID := strings.TrimSpace(r.FormValue("object_type")), strings.TrimSpace(r.FormValue("object_id"))
	formName := r.FormValue("display_name")
	query := r.URL.Query()
	keepList := method != http.MethodPost && query.Has("list_type")
	listType, listID := query.Get("list_type"), query.Get("list_id")

	renderFormError := func(filterID, message string) {
		request, filterType := r, objectType
		if keepList {
			filterType, filterID = listType, listID
			request = objectsRequestForURL(r, string(objectpages.SelectionURL(listType, listID, objectType, objectID)))
		}

		h.renderObjectsPageWithForm(w, request, filterType, method != http.MethodPost, filterID,
			dialogForMethod(method), message, objectID, formName, render.ReadOnly)
	}

	if parseErr != nil {
		renderFormError("", "Invalid form submission.")

		return
	}

	ctx := backend.RequestContext(r)

	manifest, err := h.reader.GetManifest(ctx)
	if err != nil {
		h.renderObjectsLoadError(w, r, err, false, render.ReadOnly)

		return
	}

	if objectType == "" || !manifestHasObjectType(manifest, objectType) {
		renderFormError("", "Choose a valid object type.")

		return
	}

	if objectID == "" {
		renderFormError("", "Object ID is required.")

		return
	}

	switch method {
	case http.MethodPost, http.MethodPut:
		err = h.writer.SetObject(ctx, objectType, objectID, strings.TrimSpace(formName))
	case http.MethodDelete:
		err = h.writer.DeleteObject(ctx, objectType, objectID, true)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

		return
	}

	if err != nil {
		if !renderObjectsFailure(w, r, err, render.WriteUnconfirmed) {
			renderFormError(objectID, err.Error())
		}

		return
	}

	h.renderObjectsPageForURL(w, r, objectsPageAfterMutation(method, listType, listID, objectType, objectID, keepList))
}

func objectsMutationMethod(r *http.Request) string {
	if r.Method != http.MethodPost {
		return r.Method
	}

	switch r.PostForm.Get("object_action") {
	case "":
		return http.MethodPost
	case "edit":
		return http.MethodPut
	case "delete":
		return http.MethodDelete
	default:
		return ""
	}
}

func objectsPageAfterMutation(method, listType, listID, objectType, objectID string, keepList bool) string {
	if !keepList {
		if method == http.MethodDelete {
			return objectsPageURL(objectType, "")
		}

		return objectsURL(objectType, objectID)
	}

	if method != http.MethodDelete {
		return string(objectpages.SelectionURL(listType, listID, objectType, objectID))
	}

	if listType == objectType && listID == objectID {
		listID = ""
	}

	return objectsPageURL(listType, listID)
}

// renderObjectsFailure handles rendering of failure messages for object operations and returns true if the failure was handled.
func renderObjectsFailure(w http.ResponseWriter, r *http.Request, err error, outcome render.WriteOutcome) bool {
	target := ""

	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodDelete:
		target = "#objects-" + dialogForMethod(r.Method) + "-dialog-feedback"
	}

	return render.TopazFailure(w, r, err, "directory", "objects", target, outcome)
}

func dialogForMethod(method string) string {
	if method == http.MethodPut {
		return "edit"
	}

	if method == http.MethodDelete {
		return "delete"
	}

	return "create"
}

func manifestHasObjectType(manifest *domain.DirectoryManifest, objectType string) bool {
	if manifest == nil {
		return false
	}

	_, ok := directoryManifestTypes(manifest)[objectType]

	return ok
}

func objectsURL(objectType, objectID string) string {
	return string(partials.ObjectURL(objectType, objectID))
}

func objectsPageURL(objectType, objectID string) string {
	if objectType == "" && objectID == "" {
		return directoryObjectsPath
	}

	return objectsURL(objectType, objectID)
}

// nextObjectsPageURL constructs the URL for the next page of objects based on the object type and page token.
func nextObjectsPageURL(objectType, pageToken string) string {
	query := make(url.Values)
	query.Set("object_type", objectType)
	query.Set("page_token", pageToken)

	return directoryObjectsPath + "?" + query.Encode()
}

func (h Handler) renderObjectsPageForURL(w http.ResponseWriter, r *http.Request, pageURL string) {
	if render.HTMXTargetID(r) == "" {
		http.Redirect(w, r, pageURL, http.StatusSeeOther)

		return
	}

	w.Header().Set("Hx-Push-Url", pageURL)

	pageRequest := objectsRequestForURL(r, pageURL)
	query := pageRequest.URL.Query()
	objectID := query.Get("object_id")
	h.renderObjectsPageWithForm(w, pageRequest, query.Get("object_type"), objectID != "", objectID, "", "", "", "", render.WriteCompleted)
}

func objectsRequestForURL(r *http.Request, pageURL string) *http.Request {
	pageRequest := r.Clone(r.Context())

	parsedURL, err := url.Parse(pageURL)
	if err == nil {
		pageRequest.URL = parsedURL
	}

	return pageRequest
}

func (h Handler) renderObjectsPageWithForm(w http.ResponseWriter, r *http.Request, objectType string,
	selected bool, objectID, dialog, dialogError, formID, formName string, outcome render.WriteOutcome,
) {
	ctx := backend.RequestContext(r)
	query := r.URL.Query()
	pageToken := query.Get("page_token")
	selectedType, selectedID := query.Get("selected_type"), query.Get("selected_id")
	isPagingRequest := pageToken != ""

	manifest, err := h.reader.GetManifest(ctx)
	if err != nil {
		h.renderObjectsLoadError(w, r, err, isPagingRequest, outcome)

		return
	}

	objectTypeOptions := manifestTypeOptions(manifest, objectType)
	if objectType != "" && !containsTypeOption(objectTypeOptions, objectType) {
		objectType = ""
		objectID = ""
		objectTypeOptions = manifestTypeOptions(manifest, objectType)
	}

	if objectType == "" {
		objectID = ""
	}

	var (
		objects        *domain.DirectoryObjectsResponse
		filteredObject *domain.DirectoryObject
	)

	if objectType != "" && objectID != "" && selected {
		filteredObject, err = h.reader.GetObject(ctx, objectType, objectID)
		if filteredObject != nil {
			results := []domain.DirectoryObject{*filteredObject}
			objects = &domain.DirectoryObjectsResponse{Results: &results}
		}
	} else {
		objects, err = h.reader.GetObjects(ctx, objectType, pageToken)
	}

	if err != nil {
		h.renderObjectsLoadError(w, r, err, isPagingRequest, outcome)

		return
	}

	view := newObjectsView(objects, objectType, objectID)
	view.ObjectTypeOptions = objectTypeOptions
	view.ObjectsDialog = dialog
	view.ObjectsDialogError = dialogError

	view.ObjectsFormID = formID
	view.ObjectsFormName = formName

	if view.NextToken != "" {
		view.NextPageURL = nextObjectsPageURL(view.Type, view.NextToken)
	}

	if isPagingRequest {
		render.Render(w, r, objectpages.ObjectsRows(view))

		return
	}

	if err := h.populateObjectsDetail(ctx, &view, selectedType, selectedID, filteredObject); err != nil {
		h.renderObjectsLoadError(w, r, err, false, outcome)

		return
	}

	h.renderContent(w, r, "objects", objectpages.ObjectsPage(view), base.SectionActions(r.URL.RequestURI(), "#content"))
}

func (h Handler) populateObjectsDetail(
	ctx context.Context, view *objectpages.ObjectsView, selectedType, selectedID string, filteredObject *domain.DirectoryObject,
) error {
	objectType, objectID := view.Type, view.ObjectID
	if selectedType != "" && selectedID != "" {
		view.SelectedFromList = true

		if selectedType != objectType || selectedID != objectID {
			filteredObject = nil
		}

		objectType, objectID = selectedType, selectedID
	} else if filteredObject == nil {
		return nil
	}

	detail, err := h.loadObjectsDetail(ctx, objectType, objectID, filteredObject)
	if err != nil {
		return err
	}

	if detail != nil && view.ObjectsDialog == "edit" {
		detail.DisplayName = view.ObjectsFormName
	}

	view.ObjectsDetail = detail

	return nil
}

func (h Handler) renderObjectsSelection(w http.ResponseWriter, r *http.Request, query url.Values) {
	detail, err := h.loadObjectsDetail(backend.RequestContext(r), query.Get("selected_type"), query.Get("selected_id"), nil)
	if detail == nil {
		if renderObjectsFailure(w, r, err, render.ReadOnly) {
			return
		}

		message := "Object not found."
		if err != nil {
			message = err.Error()
		}

		w.Header().Set("Hx-Retarget", "#app-feedback")
		w.Header().Set("Hx-Reswap", "innerHTML")
		w.Header().Set("Hx-Push-Url", "false")
		render.Render(w, r, partials.FeedbackMessage("Could not load object details.", message))

		return
	}

	view := objectpages.ObjectsView{
		Type:             query.Get("object_type"),
		ObjectID:         query.Get("object_id"),
		ObjectsDetail:    detail,
		SelectedFromList: true,
	}
	toolbar := base.SectionActions(r.URL.RequestURI(), "#content")
	render.Render(w, r, base.ContentUpdate(toolbar, objectpages.ObjectsDetailUpdate(view)))
}

func (h Handler) loadObjectsDetail(
	ctx context.Context, objectType, objectID string, object *domain.DirectoryObject,
) (*objectpages.ObjectsDetailView, error) {
	if objectType == "" || objectID == "" {
		return nil, nil
	}

	if object == nil {
		var err error

		object, err = h.reader.GetObject(ctx, objectType, objectID)
		if err != nil || object == nil {
			return nil, err
		}
	}

	relations, err := h.reader.GetRelationsForObject(ctx, objectType, objectID)
	if err != nil {
		return nil, err
	}

	detail := newObjectsDetailView(*object, relations)

	return &detail, nil
}

// renderObjectsLoadError handles the rendering of errors that occur while loading objects, including paging requests.
func (h Handler) renderObjectsLoadError(w http.ResponseWriter, r *http.Request, err error, isPagingRequest bool, outcome render.WriteOutcome) {
	if renderObjectsFailure(w, r, err, outcome) {
		return
	}

	if isPagingRequest {
		render.Render(w, r, objectpages.ObjectsRowsError(err.Error()))

		return
	}

	h.renderContent(w, r, "objects", objectpages.ObjectsError(err.Error()), base.SectionActions(r.URL.RequestURI(), "#content"))
}

func newObjectsView(response *domain.DirectoryObjectsResponse, objectType, objectID string) objectpages.ObjectsView {
	rows := []domain.DirectoryObject(nil)
	if response != nil && response.Results != nil {
		rows = *response.Results
	}

	view := objectpages.ObjectsView{
		Type:     objectType,
		ObjectID: objectID,
		Rows:     make([]objectpages.ObjectRow, 0, len(rows)),
	}

	if response != nil && response.Page != nil && response.Page.NextToken != nil {
		view.NextToken = *response.Page.NextToken
	}

	for _, object := range rows {
		displayName := object.ID
		if object.DisplayName != nil && *object.DisplayName != "" {
			displayName = *object.DisplayName
		}

		view.Rows = append(view.Rows, objectpages.ObjectRow{
			Type:        object.Type,
			ID:          object.ID,
			DisplayName: displayName,
		})
	}

	return view
}

func newObjectsDetailView(object domain.DirectoryObject, relations *domain.DirectoryObjectRelationsResponse) objectpages.ObjectsDetailView {
	properties := map[string]any(nil)
	if object.Properties != nil {
		properties = *object.Properties
	}

	propertiesJSON, err := json.MarshalIndent(properties, "", "  ")
	if err != nil {
		propertiesJSON = []byte("null")
	}

	view := objectpages.ObjectsDetailView{
		ObjectID:       object.ID,
		ObjectType:     object.Type,
		PropertiesCode: jsonview.HighlightJSON(string(propertiesJSON)),
	}
	if object.DisplayName != nil {
		view.DisplayName = *object.DisplayName
	}

	if relations != nil {
		view.Incoming = objectRelationRows(relations.IncomingRelations)
		view.Outgoing = objectRelationRows(relations.OutgoingRelations)
	}

	return view
}

func objectRelationRows(relations []domain.DirectoryRelation) []objectpages.ObjectRelation {
	rows := make([]objectpages.ObjectRelation, 0, len(relations))
	for _, relation := range relations {
		subjectRelation := ""
		if relation.SubjectRelation != nil {
			subjectRelation = *relation.SubjectRelation
		}

		rows = append(rows, objectpages.ObjectRelation{
			ObjectType:      relation.ObjectType,
			ObjectID:        relation.ObjectID,
			Relation:        relation.Relation,
			SubjectType:     relation.SubjectType,
			SubjectID:       relation.SubjectID,
			SubjectRelation: subjectRelation,
		})
	}

	return rows
}

package directory_test

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aserto-dev/go-topaz-ui/internal/web/directory"
	"github.com/aserto-dev/go-topaz-ui/internal/web/domain"
)

type emptyDirectoryBackend struct{}

var errEmptyDirectoryBackend = errors.New("empty directory backend method not implemented")

func (emptyDirectoryBackend) GetManifest(context.Context) (*domain.DirectoryManifest, error) {
	return &domain.DirectoryManifest{}, nil
}

func (emptyDirectoryBackend) GetManifestDocument(context.Context) (*domain.DirectoryManifestResponse, error) {
	return nil, errEmptyDirectoryBackend
}

func (emptyDirectoryBackend) GetObjects(context.Context, string, string) (*domain.DirectoryObjectsResponse, error) {
	return nil, errEmptyDirectoryBackend
}

func (emptyDirectoryBackend) GetObject(context.Context, string, string) (*domain.DirectoryObject, error) {
	return nil, errEmptyDirectoryBackend
}

func (emptyDirectoryBackend) GetRelations(
	context.Context, string, string, string, string, string, string, string,
) (*domain.DirectoryRelationsResponse, error) {
	return &domain.DirectoryRelationsResponse{}, nil
}

func (emptyDirectoryBackend) Check(context.Context, domain.DirectoryCheckRequest) (*domain.DirectoryCheckResponse, error) {
	return nil, errEmptyDirectoryBackend
}

func (emptyDirectoryBackend) GetRelationsForObject(context.Context, string, string) (*domain.DirectoryObjectRelationsResponse, error) {
	return nil, errEmptyDirectoryBackend
}

func (emptyDirectoryBackend) GetGraph(context.Context, string, string, string, string, string) (*domain.DirectoryGraphResponse, error) {
	return nil, errEmptyDirectoryBackend
}

func TestRelationsHandlerUsesInjectedBackend(t *testing.T) {
	handler := directory.NewHandler(emptyDirectoryBackend{}, nil) /////

	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ui/directory/relations", nil)
	recorder := httptest.NewRecorder()

	handler.Relations(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("Relations() status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if !strings.Contains(recorder.Body.String(), "Object Type") {
		t.Fatalf("Relations() response does not contain the relations filter")
	}
}

type relationsTestReader struct{ emptyDirectoryBackend }

func (relationsTestReader) GetManifest(context.Context) (*domain.DirectoryManifest, error) {
	manifest := domain.DirectoryManifest{
		"types": domain.DirectoryManifest{
			"group": domain.DirectoryManifest{"relations": domain.DirectoryManifest{"member": "user"}},
			"user":  domain.DirectoryManifest{},
		},
	}

	return &manifest, nil
}

func TestRelationsPopulatesDependentDropdowns(t *testing.T) {
	handler := directory.NewHandler(relationsTestReader{}, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/relations?object_type=group&subject_type=user",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Relations(recorder, request)

	body := recorder.Body.String()
	for _, want := range []string{
		`<option value="group" selected>group</option>`,
		`<option value="user" selected>user</option>`,
		`<option value="member">member</option>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Relations() response does not contain %q", want)
		}
	}
}

type recordingRelationsTestReader struct {
	relationsTestReader

	objectType  string
	objectID    string
	subjectType string
	subjectID   string
}

func (r *recordingRelationsTestReader) GetRelations(
	_ context.Context,
	objectType, objectID, _ string, subjectType, subjectID, _, _ string,
) (*domain.DirectoryRelationsResponse, error) {
	r.objectType = objectType
	r.objectID = objectID
	r.subjectType = subjectType
	r.subjectID = subjectID

	return &domain.DirectoryRelationsResponse{}, nil
}

// TestRelationsClearsIDWithoutType verifies that the object and subject IDs are cleared when their corresponding types are not specified.
// added for regression to ensure that IDs are not sent without their types.
func TestRelationsClearsIDWithoutType(t *testing.T) {
	tests := []struct {
		name       string
		requestURL string
	}{
		{name: "object ID", requestURL: "/ui/directory/relations?object_id=a"},
		{name: "subject ID", requestURL: "/ui/directory/relations?subject_id=a"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader := &recordingRelationsTestReader{}
			handler := directory.NewHandler(reader, nil)
			request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, test.requestURL, nil)
			recorder := httptest.NewRecorder()

			handler.Relations(recorder, request)

			if reader.objectType != "" || reader.objectID != "" {
				t.Errorf("GetRelations() object filter = %q:%q, want empty", reader.objectType, reader.objectID)
			}

			if reader.subjectType != "" || reader.subjectID != "" {
				t.Errorf("GetRelations() subject filter = %q:%q, want empty", reader.subjectType, reader.subjectID)
			}
		})
	}
}

type pagedRelationsTestReader struct {
	relationsTestReader

	pageToken string
}

func (r *pagedRelationsTestReader) GetRelations(
	_ context.Context,
	objectType, objectID, relation, subjectType, subjectID, subjectRelation, pageToken string,
) (*domain.DirectoryRelationsResponse, error) {
	r.pageToken = pageToken
	results := []domain.DirectoryRelation{{
		ObjectType:  objectType,
		ObjectID:    objectID,
		Relation:    relation,
		SubjectType: subjectType,
		SubjectID:   subjectID,
	}}

	response := &domain.DirectoryRelationsResponse{Results: &results}

	if pageToken == "" {
		pageCursor := "group:acmecorp|member|user:davidm@acmecorp.com"
		response.Page = &domain.DirectoryPagination{NextToken: &pageCursor}
	}

	return response, nil
}

func TestRelationsLinksEscapeObjectAndSubjectIDs(t *testing.T) {
	handler := directory.NewHandler(&pagedRelationsTestReader{}, nil)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		"/ui/directory/relations?object_type=group&object_id=one%26two&subject_type=user&subject_id=beth%2Btest%40example.com", nil)
	recorder := httptest.NewRecorder()

	handler.Relations(recorder, request)

	body := recorder.Body.String()
	for _, link := range []string{
		`href="/ui/directory/objects?object_type=group&amp;object_id=one%26two"`,
		`href="/ui/directory/objects?object_type=user&amp;object_id=beth%2Btest%40example.com"`,
	} {
		if !strings.Contains(body, link) {
			t.Errorf("Relations() response does not contain %s", link)
		}
	}
}

func TestRelationsRendersInfiniteScrollTrigger(t *testing.T) {
	reader := &pagedRelationsTestReader{}
	handler := directory.NewHandler(reader, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/relations?object_type=group&object_id=acmecorp&relation=member&subject_type=user&subject_id=davidm%40acmecorp.com",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Relations(recorder, request)

	body := recorder.Body.String()
	for _, want := range []string{
		`class="paging-trigger"`,
		`hx-trigger="revealed"`,
		`hx-swap="outerHTML"`,
		`page_token=group%3Aacmecorp%7Cmember%7Cuser%3Adavidm%40acmecorp.com`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Relations() response does not contain %q", want)
		}
	}

	if strings.Contains(body, "Next page token:") {
		t.Fatal("Relations() exposes the next page token instead of an infinite scroll trigger")
	}

	if strings.Contains(body, directory.DirectoryRelationsPath+"?"+directory.DirectoryRelationsPath) {
		t.Fatal("Relations() next page URL contains the relations path twice")
	}
}

func TestRelationsPagingPassesTokenAndReturnsRowsOnly(t *testing.T) {
	reader := &pagedRelationsTestReader{}
	handler := directory.NewHandler(reader, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/relations?object_type=group&object_id=acmecorp&relation=member"+
			"&subject_type=user&subject_id=davidm%40acmecorp.com&page_token=next-token",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Relations(recorder, request)

	if got, want := reader.pageToken, "next-token"; got != want {
		t.Fatalf("GetRelations() page token = %q, want %q", got, want)
	}

	body := recorder.Body.String()
	if !strings.Contains(body, "davidm@acmecorp.com") {
		t.Fatal("Relations() page response does not contain the relation row")
	}

	for _, unwanted := range []string{"<section", "<form", "<thead"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("Relations() page response unexpectedly contains %q", unwanted)
		}
	}
}

type objectsTestReader struct{ emptyDirectoryBackend }

func (objectsTestReader) GetManifest(context.Context) (*domain.DirectoryManifest, error) {
	manifest := domain.DirectoryManifest{
		"types": domain.DirectoryManifest{
			"doc":  domain.DirectoryManifest{},
			"user": domain.DirectoryManifest{},
		},
	}

	return &manifest, nil
}

func (objectsTestReader) GetObject(_ context.Context, objectType, objectID string) (*domain.DirectoryObject, error) {
	return &domain.DirectoryObject{Type: objectType, ID: objectID}, nil
}

func (objectsTestReader) GetObjects(_ context.Context, objectType, _ string) (*domain.DirectoryObjectsResponse, error) {
	results := []domain.DirectoryObject{{Type: objectType, ID: "beth@example.com"}}

	return &domain.DirectoryObjectsResponse{Results: &results}, nil
}

func (objectsTestReader) GetRelationsForObject(context.Context, string, string) (*domain.DirectoryObjectRelationsResponse, error) {
	return &domain.DirectoryObjectRelationsResponse{}, nil
}

type pagedObjectsTestReader struct {
	objectsTestReader

	pageToken string
}

func (r *pagedObjectsTestReader) GetObjects(
	_ context.Context,
	objectType, pageToken string,
) (*domain.DirectoryObjectsResponse, error) {
	r.pageToken = pageToken
	results := []domain.DirectoryObject{{Type: objectType, ID: "beth@example.com"}}
	response := &domain.DirectoryObjectsResponse{Results: &results}

	if pageToken == "" {
		pageCursor := "user:beth@example.com"
		response.Page = &domain.DirectoryPagination{NextToken: &pageCursor}
	}

	return response, nil
}

func TestObjectsRendersInfiniteScrollTrigger(t *testing.T) {
	reader := &pagedObjectsTestReader{}
	handler := directory.NewHandler(reader, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/objects?object_type=user",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Objects(recorder, request)

	body := recorder.Body.String()
	for _, want := range []string{
		`class="paging-trigger"`,
		`hx-trigger="revealed"`,
		`hx-swap="outerHTML"`,
		`page_token=user%3Abeth%40example.com`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Objects() response does not contain %q", want)
		}
	}
}

func TestObjectsPagingPassesTokenAndReturnsRowsOnly(t *testing.T) {
	reader := &pagedObjectsTestReader{}
	handler := directory.NewHandler(reader, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/objects?object_type=user&page_token=next-page",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Objects(recorder, request)

	if got, want := reader.pageToken, "next-page"; got != want {
		t.Fatalf("GetObjects() page token = %q, want %q", got, want)
	}

	body := recorder.Body.String()
	if !strings.Contains(body, "beth@example.com") {
		t.Fatal("Objects() page response does not contain the object row")
	}

	for _, unwanted := range []string{"<section", "<form", "<thead", "<aside"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("Objects() page response unexpectedly contains %q", unwanted)
		}
	}
}

type objectsTestWriter struct {
	setObject     bool
	deletedID     string
	deletedType   string
	withRelations bool
}

func (w *objectsTestWriter) DeleteManifest(context.Context) error { return nil }

func (w *objectsTestWriter) SetManifest(context.Context, string) error { return nil }

func (w *objectsTestWriter) SetObject(context.Context, string, string, string) error {
	w.setObject = true

	return nil
}

func (w *objectsTestWriter) DeleteObject(_ context.Context, objectType, objectID string, withRelations bool) error {
	w.deletedType = objectType
	w.deletedID = objectID
	w.withRelations = withRelations

	return nil
}

func TestObjectsNativeDeletePreservesList(t *testing.T) {
	writer := &objectsTestWriter{}
	handler := directory.NewHandler(objectsTestReader{}, writer)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/ui/directory/objects?list_type=user&list_id=", strings.NewReader("object_action=delete&object_type=user&object_id=beth%40example.com"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	recorder := httptest.NewRecorder()
	handler.Objects(recorder, request)

	if writer.setObject || writer.deletedType != "user" || writer.deletedID != "beth@example.com" || !writer.withRelations {
		t.Fatalf("native Delete did not delete the requested object and its relations: %+v", writer)
	}

	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != "/ui/directory/objects?object_type=user" {
		t.Fatalf("native Delete returned %d to %q", recorder.Code, recorder.Header().Get("Location"))
	}
}

func TestObjectsMutationPreservesPushURLAndPartialResponse(t *testing.T) {
	writer := &objectsTestWriter{}
	handler := directory.NewHandler(objectsTestReader{}, writer)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		"/ui/directory/objects",
		strings.NewReader("object_type=user&object_id=beth%40example.com&display_name=Beth"),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Hx-Request", "true")
	request.Header.Set("Hx-Target", "#content")

	recorder := httptest.NewRecorder()

	handler.Objects(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("Objects() status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if !writer.setObject {
		t.Fatal("Objects() did not call SetObject")
	}

	if got, want := recorder.Header().Get("Hx-Push-Url"), "/ui/directory/objects?object_type=user&object_id=beth%40example.com"; got != want {
		t.Fatalf("Hx-Push-Url = %q, want %q", got, want)
	}

	if !strings.Contains(recorder.Body.String(), `hx-swap-oob="true"`) {
		t.Fatal("Objects() response did not include the out-of-band section action update")
	}
}

func TestObjectsFiltersBySubmittedObjectID(t *testing.T) {
	handler := directory.NewHandler(objectsTestReader{}, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/objects?object_type=user&object_id=beth%40example.com",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Objects(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("Objects() status = %d, want %d", recorder.Code, http.StatusOK)
	}

	body := recorder.Body.String()
	if !strings.Contains(body, `<option value="user" selected>user</option>`) {
		t.Fatal("Objects() response does not contain the selected object type")
	}

	if !strings.Contains(body, `name="object_id" value="beth@example.com"`) {
		t.Fatal("Objects() response does not preserve the submitted object ID filter")
	}
}

type objectSelectionTestReader struct {
	objectsTestReader

	listCalls int
}

func (r *objectSelectionTestReader) GetObjects(_ context.Context, objectType, _ string) (*domain.DirectoryObjectsResponse, error) {
	r.listCalls++
	results := []domain.DirectoryObject{
		{Type: objectType, ID: "beth@example.com"},
		{Type: objectType, ID: "leila@example.com"},
	}

	return &domain.DirectoryObjectsResponse{Results: &results}, nil
}

func TestObjectsSelectionKeepsListFilterSeparate(t *testing.T) {
	const selection = "/ui/directory/objects?object_type=user&selected_id=beth%40example.com&selected_type=user"

	for _, tt := range []struct {
		name      string
		target    string
		listCalls int
	}{
		{name: "detail swap", target: "aside#objects-detail"},
		{name: "direct link", listCalls: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reader := &objectSelectionTestReader{}
			handler := directory.NewHandler(reader, nil)

			request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, selection, nil)
			if tt.target != "" {
				request.Header.Set("Hx-Request", "true")
				request.Header.Set("Hx-Target", tt.target)
			}

			recorder := httptest.NewRecorder()

			handler.Objects(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf("Objects() status = %d, want %d", recorder.Code, http.StatusOK)
			}

			if reader.listCalls != tt.listCalls {
				t.Errorf("GetObjects() calls = %d, want %d", reader.listCalls, tt.listCalls)
			}

			body := recorder.Body.String()
			if !strings.Contains(body, `>user:beth@example.com</h2>`) {
				t.Fatal("Objects() response does not include the selected details")
			}

			if got, want := strings.Contains(body, `class="relations-table object-table"`), tt.listCalls > 0; got != want {
				t.Errorf("Objects() includes the table = %t, want %t", got, want)
			}

			if tt.listCalls > 0 && !strings.Contains(body, `<code>leila@example.com</code>`) {
				t.Error("the selected object suppressed another row in the filtered list")
			}
		})
	}
}

func TestEvaluatorUsesManifestTypeNamesAndLoadsDefaultTypeOptions(t *testing.T) {
	handler := directory.NewHandler(objectsTestReader{}, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/evaluator",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Evaluator(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("Evaluator() status = %d, want %d", recorder.Code, http.StatusOK)
	}

	body := recorder.Body.String()
	if !strings.Contains(body, `<option value="doc" selected>doc</option>`) {
		t.Fatal("Evaluator() response does not preserve and select the default object type")
	}

	if !strings.Contains(body, `<option value="user" selected>user</option>`) {
		t.Fatal("Evaluator() response does not preserve the manifest type name")
	}

	if !strings.Contains(body, `<option value="beth@example.com">beth@example.com</option>`) {
		t.Fatal("Evaluator() did not load objects for the default types")
	}
}

func TestEvaluatorDoesNotSelectDependentValues(t *testing.T) {
	handler := directory.NewHandler(objectsTestReader{}, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/evaluator?object_type=user&subject_type=user",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Evaluator(recorder, request)

	body := recorder.Body.String()
	if !strings.Contains(body, `<option value="beth@example.com">beth@example.com</option>`) {
		t.Fatal("Evaluator() response does not contain directory objects")
	}

	if strings.Contains(body, `<option value="beth@example.com" selected>`) {
		t.Fatal("Evaluator() selected a dependent object without user input")
	}
}

func TestDirectoryEvaluatorGeneratesCopyCommands(t *testing.T) {
	handler := directory.NewHandler(objectsTestReader{}, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/evaluator?request=objects&object_type=doc&run=1&copy_tool=curl",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Evaluator(recorder, request)

	grpcurl := "grpcurl \\\n" +
		"  -insecure \\\n" +
		"  -d '{\"object_type\":\"doc\"}' \\\n" +
		"  localhost:9292 \\\n" +
		"  aserto.directory.reader.v3.Reader/GetObjects"
	curl := "curl --insecure --fail --path-as-is 'https://localhost:9393/api/v3/directory/objects?object_type=doc'"
	body := html.UnescapeString(recorder.Body.String())

	for _, want := range []string{
		`name="copy_tool" value="curl"`,
		">Curl</span>",
		`value="grpcurl" aria-pressed="false" data-copy-command-option="` + grpcurl,
		`value="curl" aria-pressed="true" data-copy-command-option="` + curl + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Evaluator response does not contain %q", want)
		}
	}
}

func TestDirectoryEvaluatorCopyRelationsIncludesBothDirections(t *testing.T) {
	handler := directory.NewHandler(objectsTestReader{}, nil)
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"/ui/directory/evaluator?request=relations&object_type=doc&object_id=beth%40example.com&run=1",
		nil,
	)
	recorder := httptest.NewRecorder()

	handler.Evaluator(recorder, request)

	const curlRelations = "curl --insecure --fail --path-as-is 'https://localhost:9393/api/v3/directory/relations?"

	curl := curlRelations + "object_id=beth%40example.com&object_type=doc&with_objects=true' && \\\n" +
		curlRelations + "subject_id=beth%40example.com&subject_type=doc&with_objects=true'"
	if !strings.Contains(html.UnescapeString(recorder.Body.String()), curl) {
		t.Errorf("Evaluator response does not contain both directions in the curl command")
	}
}

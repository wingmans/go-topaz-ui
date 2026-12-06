package authorizer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/aserto-dev/go-topaz-ui/internal/web/backend"
	"github.com/aserto-dev/go-topaz-ui/internal/web/domain"
	"github.com/aserto-dev/go-topaz-ui/internal/web/jsonview"
	"github.com/aserto-dev/go-topaz-ui/internal/web/render"
	"github.com/aserto-dev/go-topaz-ui/internal/web/requestcommand"
	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/base"

	authz "github.com/aserto-dev/go-authorizer/aserto/authorizer/v2"
	authorizerpages "github.com/aserto-dev/go-topaz-ui/internal/web/templates/pages/authorizer"
)

// - authorizer_evaluator.go contains the complete Authorizer Evaluator feature
// - parsing evaluator selections
// - building options
// - validating input
// - constructing API payloads
// - executing checks
// - formatting evaluator output

const (
	authorizerEvaluatorIs           = "IS"
	authorizerEvaluatorDecisionTree = "DECISIONTREE"
	authorizerEvaluatorQuery        = "QUERY"
	authorizerEvaluatorGateway      = "https://localhost:8383/api/v2/authz"
)

var (
	errInvalidDecisionTreeEvaluatorPayload = errors.New("invalid decision tree evaluator payload")
	errInvalidQueryEvaluatorPayload        = errors.New("invalid query evaluator payload")
	errInvalidIsEvaluatorPayload           = errors.New("invalid Is evaluator payload")
)

type authorizerEvaluatorSelection struct {
	Operation       string
	Identity        string
	IdentityType    string
	PolicyPath      string
	Decisions       string
	ResourceContext string
	Query           string
	Input           string
	PathSeparator   string
	Trace           bool
	TraceSummary    bool
	Metrics         bool
}

func readAuthorizerEvaluatorSelection(values url.Values) authorizerEvaluatorSelection {
	selection := authorizerEvaluatorSelection{
		Operation:       authorizerEvaluatorOperation(values.Get("operation")),
		Identity:        values.Get("identity"),
		IdentityType:    values.Get("identity_type"),
		PolicyPath:      values.Get("policy_path"),
		Decisions:       values.Get("decisions"),
		ResourceContext: values.Get("resource_context"),
		Query:           values.Get("query"),
		Input:           values.Get("input"),
		PathSeparator:   values.Get("path_separator"),
		Trace:           values.Get("trace") == "1",
		TraceSummary:    values.Get("trace_summary") == "1",
		Metrics:         values.Get("metrics") == "1",
	}

	if selection.IdentityType == "" {
		selection.IdentityType = "IDENTITY_TYPE_NONE"
	}

	if selection.PathSeparator == "" {
		selection.PathSeparator = "PATH_SEPARATOR_DOT"
	}

	if selection.Operation == authorizerEvaluatorIs && selection.Decisions == "" {
		selection.Decisions = `["allowed"]`
	}

	return selection
}

func (h Handler) newEvaluatorView(
	r *http.Request,
	modules *domain.AuthorizerListPoliciesResponse,
) (authorizerpages.EvaluatorView,
	requestcommand.Commands,
	error,
) {
	query := r.URL.Query()
	selection := readAuthorizerEvaluatorSelection(query)
	paths := authorizerEvaluatorPolicyPaths(modules)

	if selection.PolicyPath == "" && len(paths) > 0 {
		selection.PolicyPath = paths[0]
	}

	view := authorizerpages.EvaluatorView{
		Operation:        selection.Operation,
		OperationOptions: authorizerEvaluatorOperationOptions(selection.Operation),
		IdentityTypes:    authorizerEvaluatorIdentityTypes(selection.IdentityType),
		PathSeparators:   authorizerEvaluatorPathSeparators(selection.PathSeparator),
		PolicyPaths:      authorizerEvaluatorOptions(paths, selection.PolicyPath),
		Identity:         selection.Identity,
		IdentityType:     selection.IdentityType,
		IdentityLabel:    authorizerEvaluatorIdentityLabel(selection.IdentityType),
		IdentityHint:     authorizerEvaluatorIdentityHint(selection.IdentityType),
		PolicyPath:       selection.PolicyPath,
		Decisions:        selection.Decisions,
		ResourceContext:  selection.ResourceContext,
		Query:            selection.Query,
		Input:            selection.Input,
		PathSeparator:    selection.PathSeparator,
		Trace:            selection.Trace,
		TraceSummary:     selection.TraceSummary,
		Metrics:          selection.Metrics,
		CanRun:           authorizerEvaluatorCanRun(selection),

		RequestJSON: authorizerEvaluatorJSON(authorizerEvaluatorPayload(selection)),
	}
	if query.Get("run") != "1" || !view.CanRun {
		return view, requestcommand.Commands{}, nil
	}

	err := h.populateEvaluatorResult(backend.RequestContext(r), selection, &view)

	return view, authorizerEvaluatorCommands(selection), err
}

func authorizerEvaluatorCommands(selection authorizerEvaluatorSelection) requestcommand.Commands {
	method, path := authz.Authorizer_Is_FullMethodName, "/is"

	switch selection.Operation {
	case authorizerEvaluatorDecisionTree:
		method, path = authz.Authorizer_DecisionTree_FullMethodName, "/decisiontree"
	case authorizerEvaluatorQuery:
		method, path = authz.Authorizer_Query_FullMethodName, "/query"
	}

	payload := authorizerEvaluatorCommandPayload(selection)

	return requestcommand.Commands{
		GRPCURL: requestcommand.GRPCURL("localhost:8282", method, payload),
		Curl:    requestcommand.CurlPost(authorizerEvaluatorGateway+path, payload),
	}
}

func authorizerEvaluatorCommandPayload(selection authorizerEvaluatorSelection) map[string]any {
	payload := map[string]any{
		"identity_context": map[string]any{
			"type":     selection.IdentityType,
			"identity": selection.Identity,
		},
	}

	policyContext := map[string]any{}
	if selection.PolicyPath != "" {
		policyContext["path"] = selection.PolicyPath
	}

	if decisions := authorizerEvaluatorDecisions(selection.Decisions); decisions != nil {
		policyContext["decisions"] = decisions
	}

	if len(policyContext) > 0 {
		payload["policy_context"] = policyContext
	}

	if resourceContext := authorizerEvaluatorObject(selection.ResourceContext); resourceContext != nil {
		payload["resource_context"] = resourceContext
	}

	switch selection.Operation {
	case authorizerEvaluatorDecisionTree:
		payload["options"] = map[string]any{"path_separator": selection.PathSeparator}
	case authorizerEvaluatorQuery:
		payload["query"] = selection.Query
		if selection.Input != "" {
			payload["input"] = selection.Input
		}

		options := map[string]any{}
		if selection.Trace {
			options["trace"] = domain.AuthorizerTraceLevelFull
		}

		if selection.TraceSummary {
			options["trace_summary"] = true
		}

		if selection.Metrics {
			options["metrics"] = true
		}

		if len(options) > 0 {
			payload["options"] = options
		}
	}

	return payload
}

// populateEvaluatorResult populates the evaluator view with the result of the evaluation, including trace and trace summary if available.
func (h Handler) populateEvaluatorResult(ctx context.Context, selection authorizerEvaluatorSelection, view *authorizerpages.EvaluatorView) error {
	result, err := h.executeEvaluation(ctx, selection)
	if err != nil {
		return err
	}

	view.ResultJSON = authorizerEvaluatorJSON(result)

	queryResult, ok := result.(*domain.AuthorizerQueryResponse)
	if !ok {
		return nil
	}

	if queryResult.Trace != nil {
		view.TraceJSON = authorizerEvaluatorJSON(*queryResult.Trace)
	}

	if queryResult.TraceSummary != nil {
		view.TraceSummaryJSON = authorizerEvaluatorJSON(*queryResult.TraceSummary)
	}

	return nil
}

// executeEvaluation executes the evaluation based on the selected operation and payload.
func (h Handler) executeEvaluation(ctx context.Context, selection authorizerEvaluatorSelection) (any, error) {
	payload := authorizerEvaluatorPayload(selection)

	switch selection.Operation {
	case authorizerEvaluatorDecisionTree:
		request, ok := payload.(domain.AuthorizerDecisionTreeRequest)
		if !ok {
			return nil, fmt.Errorf("%w: %T", errInvalidDecisionTreeEvaluatorPayload, payload)
		}

		return h.authorizer.DecisionTree(ctx, request)
	case authorizerEvaluatorQuery:
		request, ok := payload.(domain.AuthorizerQueryRequest)
		if !ok {
			return nil, fmt.Errorf("%w: %T", errInvalidQueryEvaluatorPayload, payload)
		}

		return h.authorizer.Query(ctx, request)
	default:
		request, ok := payload.(domain.AuthorizerIsRequest)
		if !ok {
			return nil, fmt.Errorf("%w: %T", errInvalidIsEvaluatorPayload, payload)
		}

		return h.authorizer.Is(ctx, request)
	}
}

// handleEvaluator handles the HTTP request for the evaluator page, including loading policies,
// constructing the view, and rendering the content.
func (h Handler) handleEvaluator(w http.ResponseWriter, r *http.Request) {
	modules, err := h.authorizer.ListPolicies(backend.RequestContext(r))
	if render.TopazFailure(w, r, err, "authorizer", "evaluator", "", render.ReadOnly) {
		return
	}

	view, commands, runErr := h.newEvaluatorView(r, modules)
	if render.TopazFailure(w, r, runErr, "authorizer", "evaluator", "", render.ReadOnly) {
		return
	}

	if err != nil {
		view.Error = fmt.Sprintf("could not load policy modules: %v", err)
	} else if runErr != nil {
		view.Error = runErr.Error()
	}

	content := authorizerpages.EvaluatorPage(view, commands, r.URL.Query().Get(requestcommand.ToolField))
	h.renderContent(w, r, "evaluator", content, base.SectionActions(authorizerEvaluatorPath, "#content"))
}

// EvaluatorPreview renders the draft request from the current form values.
func EvaluatorPreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid evaluator form", http.StatusBadRequest)

		return
	}

	selection := readAuthorizerEvaluatorSelection(r.PostForm)
	requestJSON := authorizerEvaluatorJSON(authorizerEvaluatorPayload(selection))
	copyTool := r.PostForm.Get(requestcommand.ToolField)
	render.Render(w, r, authorizerpages.EvaluatorRequest(requestJSON, requestcommand.Commands{}, copyTool))
}

func authorizerEvaluatorOperation(value string) string {
	switch value {
	case authorizerEvaluatorDecisionTree, authorizerEvaluatorQuery:
		return value
	default:
		return authorizerEvaluatorIs
	}
}

// authorizerEvaluatorIdentityTypes returns the available identity types for the evaluator, marking the selected one.
func authorizerEvaluatorOperationOptions(selected string) []authorizerpages.Option {
	options := []authorizerpages.Option{
		{Value: authorizerEvaluatorIs, Label: "Is"},
		{Value: authorizerEvaluatorDecisionTree, Label: "Decision tree"},
		{Value: authorizerEvaluatorQuery, Label: "Query"},
	}
	markAuthorizerEvaluatorOption(options, selected)

	return options
}

func authorizerEvaluatorIdentityTypes(selected string) []authorizerpages.Option {
	options := []authorizerpages.Option{
		{Value: "IDENTITY_TYPE_NONE", Label: "Anonymous"},
		{Value: "IDENTITY_TYPE_JWT", Label: "JWT"},
		{Value: "IDENTITY_TYPE_SUB", Label: "Subject"},
		{Value: "IDENTITY_TYPE_MANUAL", Label: "Manual"},
	}
	markAuthorizerEvaluatorOption(options, selected)

	return options
}

// authorizerEvaluatorIdentityLabel returns the label for the given identity type.
func authorizerEvaluatorIdentityLabel(identityType string) string {
	switch identityType {
	case "IDENTITY_TYPE_SUB":
		return "Subject"
	case "IDENTITY_TYPE_JWT":
		return "JWT"
	default:
		return "Identity"
	}
}

// authorizerEvaluatorIdentityHint returns a hint for the given identity type, such as an example value.
func authorizerEvaluatorIdentityHint(identityType string) string {
	switch identityType {
	case "IDENTITY_TYPE_SUB":
		return "user@example.com"
	case "IDENTITY_TYPE_JWT":
		return "eyJ..."
	default:
		return "identity value"
	}
}

// authorizerEvaluatorPathSeparators returns the available path separators for the evaluator, marking the selected one.
func authorizerEvaluatorPathSeparators(selected string) []authorizerpages.Option {
	options := []authorizerpages.Option{
		{Value: "PATH_SEPARATOR_DOT", Label: "PATH_SEPARATOR_DOT"},
		{Value: "PATH_SEPARATOR_SLASH", Label: "PATH_SEPARATOR_SLASH"},
	}
	markAuthorizerEvaluatorOption(options, selected)

	return options
}

func authorizerEvaluatorPolicyPaths(response *domain.AuthorizerListPoliciesResponse) []string {
	if response == nil || response.Result == nil {
		return nil
	}

	paths := make([]string, 0, len(*response.Result))
	for _, module := range *response.Result {
		path := moduleDisplayPath(stringValue(module.PackagePath))
		if path != "" {
			paths = append(paths, path)
		}
	}

	sort.Strings(paths)

	return paths
}

func authorizerEvaluatorOptions(values []string, selected string) []authorizerpages.Option {
	options := make([]authorizerpages.Option, 0, len(values))
	for _, value := range values {
		options = append(options, authorizerpages.Option{Value: value, Label: value, Selected: value == selected})
	}

	return options
}

func markAuthorizerEvaluatorOption(options []authorizerpages.Option, selected string) {
	for i := range options {
		options[i].Selected = options[i].Value == selected
	}
}

// authorizerEvaluatorCanRun determines if the evaluator can run based on the current selection.
// It checks if the required fields are populated for the selected operation.
func authorizerEvaluatorCanRun(selection authorizerEvaluatorSelection) bool {
	if selection.Operation == authorizerEvaluatorQuery {
		return strings.TrimSpace(selection.Query) != ""
	}

	return true
}

// authorizerEvaluatorPayload constructs the payload for the evaluator request based on the current selection.
func authorizerEvaluatorPayload(selection authorizerEvaluatorSelection) any {
	identityType := domain.AuthorizerIdentityType(selection.IdentityType)
	identityContext := &domain.AuthorizerIdentityContext{
		Identity: &selection.Identity,
		Type:     &identityType,
	}
	policyContext := authorizerEvaluatorPolicyContext(selection)
	resourceContext := authorizerEvaluatorObject(selection.ResourceContext)

	switch selection.Operation {
	case authorizerEvaluatorDecisionTree:
		pathSeparator := domain.AuthorizerPathSeparator(selection.PathSeparator)

		return domain.AuthorizerDecisionTreeRequest{
			IdentityContext: identityContext,
			Options: &domain.AuthorizerDecisionTreeOptions{
				PathSeparator: &pathSeparator,
			},
			PolicyContext:   policyContext,
			ResourceContext: resourceContextPointer(resourceContext),
		}
	case authorizerEvaluatorQuery:
		options := domain.AuthorizerQueryOptions{
			Metrics:      selection.Metrics,
			TraceSummary: selection.TraceSummary,
		}
		if selection.Trace {
			traceLevel := domain.AuthorizerTraceLevelFull
			options.Trace = &traceLevel
		}

		return domain.AuthorizerQueryRequest{
			IdentityContext: identityContext,
			Input:           stringPointer(selection.Input),
			Options:         &options,
			PolicyContext:   policyContext,
			Query:           stringPointer(selection.Query),
			ResourceContext: resourceContextPointer(resourceContext),
		}
	default:
		return domain.AuthorizerIsRequest{
			IdentityContext: identityContext,
			PolicyContext:   policyContext,
			ResourceContext: resourceContextPointer(resourceContext),
		}
	}
}

func authorizerEvaluatorPolicyContext(selection authorizerEvaluatorSelection) *domain.AuthorizerPolicyContext {
	decisions := authorizerEvaluatorDecisions(selection.Decisions)
	if selection.PolicyPath == "" && decisions == nil {
		return nil
	}

	context := &domain.AuthorizerPolicyContext{
		Decisions: &decisions,
		Path:      stringPointer(selection.PolicyPath),
	}
	if decisions == nil {
		context.Decisions = nil
	}

	return context
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}

func resourceContextPointer(value map[string]any) *map[string]any {
	if value == nil {
		return nil
	}

	converted := value

	return &converted
}

func authorizerEvaluatorDecisions(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	var decisions []string
	if json.Unmarshal([]byte(raw), &decisions) != nil {
		return nil
	}

	return decisions
}

func authorizerEvaluatorObject(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	var value map[string]any
	if json.Unmarshal([]byte(raw), &value) != nil {
		return nil
	}

	return value
}

func authorizerEvaluatorJSON(value any) []jsonview.JSONLine {
	return jsonview.HighlightJSON(jsonview.PrettyJSON(value))
}

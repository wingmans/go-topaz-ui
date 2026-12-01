package authorizer

import "github.com/aserto-dev/go-topaz-ui/internal/web/jsonview"

type EvaluatorView struct {
	Operation        string
	OperationOptions []Option
	IdentityTypes    []Option
	PathSeparators   []Option
	PolicyPaths      []Option
	Identity         string
	IdentityType     string
	IdentityLabel    string
	IdentityHint     string
	PolicyPath       string
	Decisions        string
	ResourceContext  string
	Query            string
	Input            string
	PathSeparator    string
	Trace            bool
	TraceSummary     bool
	Metrics          bool
	CanRun           bool
	RequestJSON      []jsonview.JSONLine
	ResultJSON       []jsonview.JSONLine
	TraceJSON        []jsonview.JSONLine
	TraceSummaryJSON []jsonview.JSONLine
	Error            string
}

type Option struct {
	Value    string
	Label    string
	Selected bool
}

type ModulesView struct {
	Modules    []ModuleItem
	Definition []CodeLine
}

type ModuleItem struct {
	ID          string
	PackagePath string
	Class       string
	URL         string
}

type CodeLine struct {
	Tokens []CodeToken
}

type CodeToken struct {
	Text  string
	Class string
}

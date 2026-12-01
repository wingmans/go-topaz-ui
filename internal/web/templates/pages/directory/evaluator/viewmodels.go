package evaluator

import "github.com/aserto-dev/go-topaz-ui/internal/web/jsonview"

type EvaluatorView struct {
	Request        string
	RequestOptions []Option
	ObjectTypes    []Option
	SubjectTypes   []Option
	Objects        []Option
	Subjects       []Option
	RelationGroups []OptionGroup
	ObjectType     string
	ObjectID       string
	SubjectType    string
	SubjectID      string
	Relation       string
	ShowObjectType bool
	ShowObjectID   bool
	ShowSubject    bool
	ShowRelation   bool
	Trace          bool
	CanRun         bool
	RequestJSON    []jsonview.JSONLine
	ResultJSON     []jsonview.JSONLine
	TraceJSON      []jsonview.JSONLine
	Error          string
}

type Option struct {
	Value    string
	Label    string
	Selected bool
}

type OptionGroup struct {
	Label   string
	Options []Option
}

package objects

import (
	"net/url"

	"github.com/a-h/templ"

	"github.com/aserto-dev/go-topaz-ui/internal/web/jsonview"
	directorypages "github.com/aserto-dev/go-topaz-ui/internal/web/templates/pages/directory"
	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/partials"
)

type ObjectsView struct {
	Type               string
	ObjectID           string
	Rows               []ObjectRow
	NextToken          string
	NextPageURL        string
	ObjectTypeOptions  []directorypages.TypeOption
	ObjectsDetail      *ObjectsDetailView
	ObjectsDialog      string
	ObjectsDialogError string
	ObjectsFormID      string
	ObjectsFormName    string
	SelectedFromList   bool
}

type ObjectRow struct {
	Type        string
	ID          string
	DisplayName string
}

type ObjectRelation struct {
	ObjectType, ObjectID, Relation, SubjectType, SubjectID, SubjectRelation string
}

type ObjectsDetailView struct {
	ObjectID       string
	ObjectType     string
	DisplayName    string
	PropertiesCode []jsonview.JSONLine
	Incoming       []ObjectRelation
	Outgoing       []ObjectRelation
}

func SelectionURL(listType, listID, selectedType, selectedID string) templ.SafeURL {
	query := url.Values{"selected_type": {selectedType}, "selected_id": {selectedID}}
	if listType != "" {
		query.Set("object_type", listType)
	}

	if listID != "" {
		query.Set("object_id", listID)
	}

	return templ.URL(partials.ObjectsPath + "?" + query.Encode())
}

func mutationURL(view ObjectsView) templ.SafeURL {
	if !view.SelectedFromList {
		return partials.ObjectsPath
	}

	query := url.Values{"list_type": {view.Type}, "list_id": {view.ObjectID}}

	return templ.URL(partials.ObjectsPath + "?" + query.Encode())
}

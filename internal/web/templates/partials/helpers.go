package partials

import (
	"net/url"

	"github.com/a-h/templ"
)

const (
	ObjectsPath            = "/ui/directory/objects"
	StaleUpdateDetail      = "The update failed. Data on screen may be from the previous update."
	UnconfirmedWriteDetail = "The change may have gone through. Check the current state before trying again."
)

func ObjectURL(objectType, objectID string) templ.SafeURL {
	query := "object_type=" + url.QueryEscape(objectType)
	if objectID != "" {
		query += "&object_id=" + url.QueryEscape(objectID)
	}

	return templ.URL(ObjectsPath + "?" + query)
}

func ActiveClass(base string, active bool) string {
	if active {
		return base + " active"
	}

	return base
}

func IsObjectsPage(active string) bool {
	return active == "objects"
}

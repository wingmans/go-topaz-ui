package web

import (
	"net/http"
	"time"

	"github.com/aserto-dev/go-topaz-ui/internal/web/backend"
)

const (
	AuthorizerModulesPath   = authorizerModulesPath
	DirectoryDangerPath     = directoryDangerPath
	DirectoryDangerZonePath = directoryDangerZonePath
	DirectoryModelPath      = directoryModelPath
)

func NewWebMux(client *backend.Client) *http.ServeMux {
	return newWebMux(client)
}

func RegisterHandlersWithTimeout(mux *http.ServeMux, client *backend.Client, timeout time.Duration) {
	registerHandlers(mux, client, timeout)
}

package web

import (
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/aserto-dev/go-topaz-ui/internal/web/authorizer"
	"github.com/aserto-dev/go-topaz-ui/internal/web/backend"
	"github.com/aserto-dev/go-topaz-ui/internal/web/directory"
	"github.com/aserto-dev/go-topaz-ui/internal/web/templates/partials"
	"github.com/aserto-dev/go-topaz-ui/internal/web/timeouts"
)

const (
	directoryPath           = "/ui/directory"
	directoryRelationsPath  = "/ui/directory/relations"
	directoryModelPath      = "/ui/directory/model"
	directoryEvaluatorPath  = "/ui/directory/evaluator"
	directoryDangerPath     = "/ui/directory/danger"
	directoryDangerZonePath = "/ui/directory/danger-zone"
	directoryObjectsPath    = partials.ObjectsPath
	authorizerModulesPath   = "/ui/authorizer/modules"
	authorizerEvaluatorPath = "/ui/authorizer/evaluator"
)

func ServeWeb(addr string) error {
	client, closeClients, err := backend.NewFromEnv()
	if err != nil {
		return err
	}

	return serveWeb(addr, newWebMux(client), closeClients)
}

// ServeWebWithConfig starts the web server with explicit Topaz client settings
// and embedded static assets supplied by the caller.
func ServeWebWithConfig(addr string, cfg *backend.Config, staticFS fs.FS) error {
	client, closeClients, err := backend.NewFromConfig(cfg)
	if err != nil {
		return err
	}

	mux := newWebMuxWithStaticHandler(client, http.FileServer(http.FS(staticFS)))

	return serveWeb(addr, mux, closeClients)
}

func serveWeb(addr string, mux *http.ServeMux, closeClients func() error) error {
	defer func() {
		if err := closeClients(); err != nil {
			log.Printf("close Topaz clients: %v", err)
		}
	}()

	server := new(http.Server)
	server.Addr = addr
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestTarget := r.URL.EscapedPath()
		if query := r.URL.Query().Encode(); query != "" {
			requestTarget += "?" + query
		}

		log.Printf("incoming HTTP request: %s %s", r.Method, requestTarget) //nolint:gosec // Path and query are escaped before logging.

		mux.ServeHTTP(w, r)
	})
	server.ReadHeaderTimeout = timeouts.ReadHeader

	log.Printf("serving web UI on http://%s", addr)

	return server.ListenAndServe()
}

// RegisterHandlersWithClient registers all handlers given a client.
func RegisterHandlersWithClient(mux *http.ServeMux, client *backend.Client) error {
	registerHandlers(mux, client, timeouts.TopazRequest)

	return nil
}

func registerHandlers(mux *http.ServeMux, client *backend.Client, timeout time.Duration) {
	authorizerHandler := authorizer.NewHandler(client.Authorizer)
	directoryHandler := directory.NewHandler(client.DirectoryReader, client.DirectoryWriter)

	mux.HandleFunc(directoryPath, redirectToDirectoryModel)
	mux.HandleFunc(directoryPath+"/", redirectToDirectoryModel)
	mux.HandleFunc(authorizerEvaluatorPath, backend.WithRequestDeadline(authorizerHandler.Evaluator, timeout))
	mux.HandleFunc("POST "+authorizerEvaluatorPath+"/preview", authorizer.EvaluatorPreview)
	mux.HandleFunc(authorizerModulesPath, backend.WithRequestDeadline(authorizerHandler.Modules, timeout))
	mux.HandleFunc(directoryDangerPath, backend.WithRequestDeadline(directoryHandler.DangerZone, timeout))
	mux.HandleFunc(directoryDangerZonePath, backend.WithRequestDeadline(directoryHandler.DangerZone, timeout))
	mux.HandleFunc(directoryEvaluatorPath, backend.WithRequestDeadline(directoryHandler.Evaluator, timeout))
	mux.HandleFunc(directoryModelPath, backend.WithRequestDeadline(directoryHandler.Model, timeout))
	mux.HandleFunc(directoryObjectsPath, backend.WithRequestDeadline(directoryHandler.Objects, timeout))
	mux.HandleFunc(directoryRelationsPath, backend.WithRequestDeadline(directoryHandler.Relations, timeout))
}

func newWebMux(client *backend.Client) *http.ServeMux {
	staticHandler := http.StripPrefix("/static/", http.FileServer(http.Dir("static")))
	return newWebMuxWithStaticHandler(client, staticHandler)
}

func newWebMuxWithStaticHandler(client *backend.Client, staticHandler http.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/static/", staticHandler)
	mux.HandleFunc("/", handleIndex)

	registerHandlers(mux, client, timeouts.TopazRequest)

	return mux
}

func redirectToDirectoryModel(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, directoryModelPath, http.StatusFound)
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)

		return
	}

	http.Redirect(w, r, authorizerModulesPath, http.StatusFound)
}

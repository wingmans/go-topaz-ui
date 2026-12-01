package timeouts

import "time"

const (
	// TopazRequest is the total budget for all Topaz calls in one UI request.
	TopazRequest = 8 * time.Second

	// BrowserRequest allows extra time for the app to render and return a Topaz timeout.
	BrowserRequest = 15 * time.Second

	// ReadHeader limits how long the HTTP server waits for incoming request headers.
	ReadHeader = 5 * time.Second
)

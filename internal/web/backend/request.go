package backend

import (
	"context"
	"net/http"
	"time"
)

type requestContextKey struct{}

// WithRequestDeadline gives all backend calls in a request the same deadline.
// The HTTP request context stays available for rendering after Topaz times out.
func WithRequestDeadline(next http.HandlerFunc, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		next(w, r.WithContext(context.WithValue(r.Context(), requestContextKey{}, ctx)))
	}
}

func RequestContext(r *http.Request) context.Context {
	ctx, ok := r.Context().Value(requestContextKey{}).(context.Context)
	if ok {
		return ctx
	}

	return r.Context()
}

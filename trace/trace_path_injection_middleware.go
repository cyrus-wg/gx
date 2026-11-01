package trace

import (
	"net/http"

	"github.com/cyrus-wg/gx/logger"
)

func TracePathInjectionMiddleware(path string) func(next http.Handler) http.Handler {

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ok := SetTracePath(r.Context(), path); !ok {
				logger.Warn(r.Context(), "Failed to set trace id in trace middleware context")
			}

			next.ServeHTTP(w, r)
		})
	}
}

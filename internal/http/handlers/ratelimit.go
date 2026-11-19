package handlers

import (
	"net/http"
	"time"

	"github.com/go-chi/httprate"

	"github.com/sakid00/enmasse-be/internal/domain"
)

func RateLimit(n int, window time.Duration) func(http.Handler) http.Handler {
	return httprate.LimitBy(n, window, httprate.KeyByIP, httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, domain.ErrOTPRateLimited)
	}))
}

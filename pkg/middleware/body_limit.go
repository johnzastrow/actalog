package middleware

import (
	"mime"
	"net/http"
)

// BodyLimits sets the largest request body accepted, in bytes.
type BodyLimits struct {
	Default   int64            // JSON and everything else
	Multipart int64            // multipart/form-data uploads
	Paths     map[string]int64 // exact URL paths that need a different limit
}

// BodyLimit rejects request bodies over the configured size. Reads past the
// limit fail, so a client that omits or lies about Content-Length is also cut off.
func BodyLimit(limits BodyLimits) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := limits.Default
			if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && mediaType == "multipart/form-data" {
				limit = limits.Multipart
			}
			if pathLimit, ok := limits.Paths[r.URL.Path]; ok {
				limit = pathLimit
			}

			if r.ContentLength > limit {
				http.Error(w, `{"message":"Request body too large"}`, http.StatusRequestEntityTooLarge)
				return
			}
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/johnzastrow/actalog/pkg/logger"
)

// loggingResponseWriter wraps http.ResponseWriter to capture status code and response size
type loggingResponseWriter struct {
	http.ResponseWriter
	status int
	size   int
	body   *bytes.Buffer
}

func (rw *loggingResponseWriter) WriteHeader(code int) {
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *loggingResponseWriter) Write(b []byte) (int, error) {
	size, err := rw.ResponseWriter.Write(b)
	rw.size += size
	// Capture response body for error responses
	if rw.status >= 400 && rw.body != nil {
		rw.body.Write(b)
	}
	return size, err
}

// maxLoggedBody is the largest request body that is parsed for debug logging.
const maxLoggedBody = 64 << 10

// prefixedBody replays the bytes already read for logging, then the rest.
type prefixedBody struct {
	io.Reader
	io.Closer
}

// errReader replays an error hit while reading the prefix, or nothing.
type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	return 0, io.EOF
}

// describeBody renders a request body for the debug log with secrets removed.
func describeBody(body []byte) string {
	if len(body) > maxLoggedBody {
		return fmt.Sprintf("[over %d bytes, not logged]", maxLoggedBody)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(body, &fields); err != nil {
		if len(body) > 200 {
			return string(body[:200]) + "... [truncated]"
		}
		return string(body)
	}
	for key := range fields {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "password") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			fields[key] = "[REDACTED]"
		}
	}
	sanitized, err := json.Marshal(fields)
	if err != nil {
		return "[unprintable]"
	}
	return string(sanitized)
}

// LoggingMiddleware creates a middleware that logs HTTP requests with detailed information
func LoggingMiddleware(log *logger.Logger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Capture request body for non-GET requests (for debugging)
			var requestBody string
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Body != nil {
				// Read only a bounded prefix: this runs before authentication, so
				// buffering the whole body would let anyone exhaust memory.
				prefix, err := io.ReadAll(io.LimitReader(r.Body, maxLoggedBody+1))
				r.Body = &prefixedBody{Reader: io.MultiReader(bytes.NewReader(prefix), errReader{err}, r.Body), Closer: r.Body}
				requestBody = describeBody(prefix)
			}

			// Wrap response writer to capture status and body
			wrapped := &loggingResponseWriter{
				ResponseWriter: w,
				status:         http.StatusOK,
				body:           &bytes.Buffer{},
			}

			// Get route pattern from chi router
			routePattern := "-"
			rctx := chi.RouteContext(r.Context())
			if rctx != nil && rctx.RoutePattern() != "" {
				routePattern = rctx.RoutePattern()
			}

			// Extract user info from context if available
			userID := "-"
			userEmail := "-"
			if uid, ok := r.Context().Value("user_id").(int64); ok {
				userID = strconv.FormatInt(uid, 10)
			}
			if email, ok := r.Context().Value("user_email").(string); ok {
				userEmail = email
				_ = userEmail // Will use later for detailed logs
			}

			// Log request start
			log.Debug("=> %s %s user=%s route=%s remote=%s ua=%s",
				r.Method, r.URL.Path, userID, routePattern, r.RemoteAddr, r.UserAgent())

			if requestBody != "" {
				log.Debug("   body=%s", requestBody)
			}

			if len(r.URL.RawQuery) > 0 {
				log.Debug("   query=%s", r.URL.RawQuery)
			}

			// Call the next handler
			next.ServeHTTP(wrapped, r)

			// Calculate duration
			duration := time.Since(start)

			// Determine log level based on status code
			statusClass := wrapped.status / 100

			// Build base log message
			logMsg := "%s %s status=%d duration=%v size=%d bytes user=%s route=%s"
			logArgs := []interface{}{
				r.Method,
				r.URL.Path,
				wrapped.status,
				duration,
				wrapped.size,
				userID,
				routePattern,
			}

			// Add query params if present
			if len(r.URL.RawQuery) > 0 {
				logMsg += " query=%s"
				logArgs = append(logArgs, r.URL.RawQuery)
			}

			// Add error response body for 4xx/5xx
			if wrapped.status >= 400 && wrapped.body.Len() > 0 {
				errorBody := wrapped.body.String()
				// Truncate long error messages
				if len(errorBody) > 500 {
					errorBody = errorBody[:500] + "... [truncated]"
				}
				logMsg += " error_response=%s"
				logArgs = append(logArgs, strings.TrimSpace(errorBody))
			}

			// Log based on status code
			switch {
			case statusClass == 5:
				log.Error(logMsg, logArgs...)
			case statusClass == 4:
				log.Warn(logMsg, logArgs...)
			case statusClass == 3:
				log.Info(logMsg, logArgs...)
			default:
				log.Info(logMsg, logArgs...)
			}

			// Log slow requests (> 1 second)
			if duration > time.Second {
				log.Warn("SLOW REQUEST: %s %s took %v", r.Method, r.URL.Path, duration)
			}
		})
	}
}

// RequestIDMiddleware adds a unique request ID to each request
func RequestIDMiddleware(log *logger.Logger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := r.Header.Get("X-Request-ID")
			if requestID == "" {
				requestID = generateRequestID()
			}

			// Add to response headers
			w.Header().Set("X-Request-ID", requestID)

			// Log request ID for correlation
			log.Debug("request_id=%s %s %s", requestID, r.Method, r.URL.Path)

			next.ServeHTTP(w, r)
		})
	}
}

// generateRequestID generates a simple request ID
func generateRequestID() string {
	return time.Now().Format("20060102150405.000000")
}

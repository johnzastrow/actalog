package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/johnzastrow/actalog/pkg/auth"
)

// ContextKey is a custom type for context keys to avoid collisions
type ContextKey string

const (
	// UserIDKey is the context key for user ID
	UserIDKey ContextKey = "userID"
	// UserEmailKey is the context key for user email
	UserEmailKey ContextKey = "userEmail"
	// UserRoleKey is the context key for user role
	UserRoleKey ContextKey = "userRole"
)

// Auth is a middleware that validates JWT tokens
func Auth(jwtSecret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Get token from Authorization header
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				http.Error(w, `{"message":"Missing authorization header"}`, http.StatusUnauthorized)
				return
			}

			// Extract token from "Bearer <token>"
			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || parts[0] != "Bearer" {
				http.Error(w, `{"message":"Invalid authorization header format"}`, http.StatusUnauthorized)
				return
			}

			tokenString := parts[1]

			// Validate token
			claims, err := auth.ValidateToken(tokenString, jwtSecret)
			if err != nil {
				http.Error(w, `{"message":"Invalid or expired token"}`, http.StatusUnauthorized)
				return
			}

			// Add user info to context
			ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
			ctx = context.WithValue(ctx, UserEmailKey, claims.Email)
			ctx = context.WithValue(ctx, UserRoleKey, claims.Role)

			// Call next handler with updated context
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// OptionalAuth authenticates a request that carries a token and lets a request
// without one through as anonymous. A token that is present but invalid is still
// rejected, so clients refresh it instead of silently seeing less data.
func OptionalAuth(jwtSecret string) func(http.Handler) http.Handler {
	authenticate := Auth(jwtSecret)
	return func(next http.Handler) http.Handler {
		authenticated := authenticate(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "" {
				next.ServeHTTP(w, r)
				return
			}
			authenticated.ServeHTTP(w, r)
		})
	}
}

// UserStateFunc reports a user's current role and whether the account may be
// used. It returns active=false for disabled and deleted accounts.
type UserStateFunc func(userID int64) (role string, active bool, err error)

// CurrentUserState checks the authenticated user against the database, so that
// disabling, deleting or changing the role of an account takes effect at once
// and not when its access token expires. It must run after Auth or OptionalAuth;
// anonymous requests pass through unchanged.
func CurrentUserState(lookup UserStateFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := GetUserID(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			role, active, err := lookup(userID)
			if err != nil {
				http.Error(w, `{"message":"Unable to verify account"}`, http.StatusInternalServerError)
				return
			}
			if !active {
				http.Error(w, `{"message":"Invalid or expired token"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), UserRoleKey, role)))
		})
	}
}

// GetUserID extracts user ID from context
func GetUserID(ctx context.Context) (int64, bool) {
	userID, ok := ctx.Value(UserIDKey).(int64)
	return userID, ok
}

// GetUserEmail extracts user email from context
func GetUserEmail(ctx context.Context) (string, bool) {
	email, ok := ctx.Value(UserEmailKey).(string)
	return email, ok
}

// GetUserRole extracts user role from context
func GetUserRole(ctx context.Context) (string, bool) {
	role, ok := ctx.Value(UserRoleKey).(string)
	return role, ok
}

// AdminOnly is a middleware that restricts access to admin users only
func AdminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract user role from context (must have Auth middleware before this)
		role, ok := GetUserRole(r.Context())
		if !ok {
			http.Error(w, `{"message":"Unauthorized: no user context found"}`, http.StatusUnauthorized)
			return
		}

		// Check if user is admin
		if role != "admin" {
			http.Error(w, `{"message":"Forbidden: admin access required"}`, http.StatusForbidden)
			return
		}

		// User is admin, proceed to next handler
		next.ServeHTTP(w, r)
	})
}

// CoachOrAdmin is a middleware that restricts access to coach or admin users
func CoachOrAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role, ok := GetUserRole(r.Context())
		if !ok {
			http.Error(w, `{"message":"Unauthorized: no user context found"}`, http.StatusUnauthorized)
			return
		}

		if role != "coach" && role != "admin" {
			http.Error(w, `{"message":"Forbidden: coach or admin access required"}`, http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

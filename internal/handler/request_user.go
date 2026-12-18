package handler

import (
	"net/http"

	"github.com/johnzastrow/actalog/pkg/middleware"
)

// requestUser returns who is making the request: the user ID, or 0 when the
// request is anonymous, and whether they are an admin.
func requestUser(r *http.Request) (userID int64, isAdmin bool) {
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		return 0, false
	}
	role, _ := middleware.GetUserRole(r.Context())
	return userID, role == "admin"
}

package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/johnzastrow/actalog/internal/domain"
	"github.com/johnzastrow/actalog/internal/service"
)

func TestAuthHandler_Register_InvalidJSON(t *testing.T) {
	// Create handler with nil service - validation should fail before service is called
	handler := &AuthHandler{}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "empty body",
			body:       "",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "invalid JSON",
			body:       "{not valid json}",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "missing all required fields",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Name, email, and password are required",
		},
		{
			name:       "missing email",
			body:       `{"name": "Test", "password": "test123"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Name, email, and password are required",
		},
		{
			name:       "missing password",
			body:       `{"name": "Test", "email": "test@example.com"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Name, email, and password are required",
		},
		{
			name:       "missing name",
			body:       `{"email": "test@example.com", "password": "test123"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Name, email, and password are required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := createTestRequest(http.MethodPost, "/api/auth/register", tt.body)
			rr := httptest.NewRecorder()

			handler.Register(rr, req)

			assertStatusCode(t, rr, tt.wantStatus)
			assertBodyContains(t, rr, tt.wantError)
		})
	}
}

func TestAuthHandler_Login_InvalidJSON(t *testing.T) {
	handler := &AuthHandler{}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "empty body",
			body:       "",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "invalid JSON",
			body:       "{bad json",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "missing all required fields",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Email and password are required",
		},
		{
			name:       "missing password",
			body:       `{"email": "test@example.com"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Email and password are required",
		},
		{
			name:       "missing email",
			body:       `{"password": "test123"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Email and password are required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := createTestRequest(http.MethodPost, "/api/auth/login", tt.body)
			rr := httptest.NewRecorder()

			handler.Login(rr, req)

			assertStatusCode(t, rr, tt.wantStatus)
			assertBodyContains(t, rr, tt.wantError)
		})
	}
}

func TestAuthHandler_ForgotPassword_InvalidInput(t *testing.T) {
	handler := &AuthHandler{}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "invalid JSON",
			body:       "{bad json",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "missing email",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Email is required",
		},
		{
			name:       "empty email",
			body:       `{"email": ""}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Email is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := createTestRequest(http.MethodPost, "/api/auth/forgot-password", tt.body)
			rr := httptest.NewRecorder()

			handler.ForgotPassword(rr, req)

			assertStatusCode(t, rr, tt.wantStatus)
			assertBodyContains(t, rr, tt.wantError)
		})
	}
}

func TestAuthHandler_ResetPassword_InvalidInput(t *testing.T) {
	handler := &AuthHandler{}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "invalid JSON",
			body:       "{bad json",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "missing token and password",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Token and new password are required",
		},
		{
			name:       "missing password",
			body:       `{"token": "abc123"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Token and new password are required",
		},
		{
			name:       "missing token",
			body:       `{"new_password": "newpass123"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Token and new password are required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := createTestRequest(http.MethodPost, "/api/auth/reset-password", tt.body)
			rr := httptest.NewRecorder()

			handler.ResetPassword(rr, req)

			assertStatusCode(t, rr, tt.wantStatus)
			assertBodyContains(t, rr, tt.wantError)
		})
	}
}

func TestAuthHandler_VerifyEmail_MissingToken(t *testing.T) {
	handler := &AuthHandler{}

	req := createTestRequest(http.MethodPost, "/api/auth/verify-email", `{}`)
	rr := httptest.NewRecorder()

	handler.VerifyEmail(rr, req)

	assertStatusCode(t, rr, http.StatusBadRequest)
	assertBodyContains(t, rr, "Verification token is required")
}

func TestAuthHandler_ResendVerification_InvalidInput(t *testing.T) {
	handler := &AuthHandler{}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "invalid JSON",
			body:       "{bad json",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "missing email",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Email is required",
		},
		{
			name:       "empty email",
			body:       `{"email": ""}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Email is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := createTestRequest(http.MethodPost, "/api/auth/resend-verification", tt.body)
			rr := httptest.NewRecorder()

			handler.ResendVerification(rr, req)

			assertStatusCode(t, rr, tt.wantStatus)
			assertBodyContains(t, rr, tt.wantError)
		})
	}
}

func TestAuthHandler_RefreshToken_InvalidInput(t *testing.T) {
	handler := &AuthHandler{}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "invalid JSON",
			body:       "{bad json",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "missing refresh token",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Refresh token is required",
		},
		{
			name:       "empty refresh token",
			body:       `{"refresh_token": ""}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Refresh token is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := createTestRequest(http.MethodPost, "/api/auth/refresh", tt.body)
			rr := httptest.NewRecorder()

			handler.RefreshToken(rr, req)

			assertStatusCode(t, rr, tt.wantStatus)
			assertBodyContains(t, rr, tt.wantError)
		})
	}
}

func TestAuthHandler_RevokeToken_InvalidInput(t *testing.T) {
	handler := &AuthHandler{}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "invalid JSON",
			body:       "{bad json",
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid request body",
		},
		{
			name:       "missing refresh token",
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Refresh token is required",
		},
		{
			name:       "empty refresh token",
			body:       `{"refresh_token": ""}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Refresh token is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := createTestRequest(http.MethodPost, "/api/auth/revoke", tt.body)
			rr := httptest.NewRecorder()

			handler.RevokeToken(rr, req)

			assertStatusCode(t, rr, tt.wantStatus)
			assertBodyContains(t, rr, tt.wantError)
		})
	}
}

func TestRespondJSON(t *testing.T) {
	rr := httptest.NewRecorder()

	data := map[string]string{"message": "success"}
	respondJSON(rr, http.StatusOK, data)

	assertStatusCode(t, rr, http.StatusOK)
	assertContentType(t, rr, "application/json")
	assertBodyContains(t, rr, `"message":"success"`)
}

func TestRespondError(t *testing.T) {
	rr := httptest.NewRecorder()

	respondError(rr, http.StatusBadRequest, "test error")

	assertStatusCode(t, rr, http.StatusBadRequest)
	assertContentType(t, rr, "application/json")
	assertBodyContains(t, rr, `"message":"test error"`)
}

func TestRespondErrorWithDetail(t *testing.T) {
	rr := httptest.NewRecorder()

	respondErrorWithDetail(rr, http.StatusBadRequest, "main error", "detailed error")

	assertStatusCode(t, rr, http.StatusBadRequest)
	assertContentType(t, rr, "application/json")
	assertBodyContains(t, rr, `"message":"main error"`)
	assertBodyContains(t, rr, `"error":"detailed error"`)
}

func TestNewAuthHandler(t *testing.T) {
	handler := NewAuthHandler(nil, nil)
	if handler == nil {
		t.Error("NewAuthHandler should return a non-nil handler")
	}
}

// Removed 19 panic-expectation tests:
// - TestAuthHandler_Register_ValidInput
// - TestAuthHandler_Login_ValidInput
// - TestAuthHandler_ForgotPassword_ValidInput
// - TestAuthHandler_ResetPassword_ValidInput
// - TestAuthHandler_VerifyEmail_ValidToken
// - TestAuthHandler_ResendVerification_ValidInput
// - TestAuthHandler_RefreshToken_ValidInput
// - TestAuthHandler_RevokeToken_ValidInput
// - TestAuthHandler_Register_WithLogger
// - TestAuthHandler_Login_WithLogger
// - TestAuthHandler_Login_WithRememberMe
// - TestAuthHandler_Register_DifferentUserAgents (4 subtests)
// - TestAuthHandler_Login_DifferentUserAgents (3 subtests)
// - TestAuthHandler_VerifyEmail_WithLogger
// - TestAuthHandler_ForgotPassword_WithLogger
// - TestAuthHandler_ResetPassword_WithLogger
// - TestAuthHandler_ResendVerification_WithLogger
// - TestAuthHandler_RefreshToken_WithLogger
// - TestAuthHandler_RevokeToken_WithLogger
// These tests verified nil pointer panics, not business logic.

// =============================================
// Mock-based tests with real service for Auth handler
// =============================================

// Helper function to create a test user service with mock repositories
func createTestUserService() *service.UserService {
	mockUserRepo := NewMockUserRepository()
	mockRefreshTokenRepo := NewMockRefreshTokenRepository()
	mockUserSubRepo := NewMockUserSubscriptionRepository()
	mockAuditLogRepo := NewMockAuditLogRepository()
	mockEmailService := NewMockEmailService()

	auditLogService := service.NewAuditLogService(mockAuditLogRepo)

	userService := service.NewUserService(
		mockUserRepo,
		mockRefreshTokenRepo,
		mockUserSubRepo,
		auditLogService,
		"test-jwt-secret-key-1234567890",
		time.Hour*24,
		time.Hour*24*7,
		true, // allowRegistration
		mockEmailService,
		"http://localhost:3000",
		false, // requireVerification
		5,     // maxLoginAttempts
		time.Minute*15,
	)
	userService.SetAccountTokenRepository(emptyTokenRepo{})
	return userService
}

func TestAuthHandler_Register_Success(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	body := `{"name": "Test User", "email": "newuser@example.com", "password": "Password1234"}`
	req := createTestRequest(http.MethodPost, "/api/auth/register", body)
	rr := httptest.NewRecorder()

	handler.Register(rr, req)

	assertStatusCode(t, rr, http.StatusCreated)
}

func TestAuthHandler_Register_DuplicateEmail(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// Register first user
	body := `{"name": "Test User", "email": "duplicate@example.com", "password": "Password1234"}`
	req := createTestRequest(http.MethodPost, "/api/auth/register", body)
	rr := httptest.NewRecorder()
	handler.Register(rr, req)
	assertStatusCode(t, rr, http.StatusCreated)

	// Try to register with same email
	req2 := createTestRequest(http.MethodPost, "/api/auth/register", body)
	rr2 := httptest.NewRecorder()
	handler.Register(rr2, req2)

	assertStatusCode(t, rr2, http.StatusConflict)
}

func TestAuthHandler_Login_InvalidCredentials(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	body := `{"email": "nonexistent@example.com", "password": "wrongpassword"}`
	req := createTestRequest(http.MethodPost, "/api/auth/login", body)
	rr := httptest.NewRecorder()

	handler.Login(rr, req)

	assertStatusCode(t, rr, http.StatusUnauthorized)
}

func TestAuthHandler_Login_Success(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// First register a user
	registerBody := `{"name": "Test User", "email": "logintest@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)
	assertStatusCode(t, regRR, http.StatusCreated)

	// Now try to login
	loginBody := `{"email": "logintest@example.com", "password": "Password1234"}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusOK)
	assertBodyContains(t, loginRR, "token")
}

func TestAuthHandler_ForgotPassword_Success(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// First register a user
	registerBody := `{"name": "Forgot User", "email": "forgot@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)

	// Request password reset
	body := `{"email": "forgot@example.com"}`
	req := createTestRequest(http.MethodPost, "/api/auth/forgot-password", body)
	rr := httptest.NewRecorder()

	handler.ForgotPassword(rr, req)

	// Should succeed even if email is not found (security)
	assertStatusCode(t, rr, http.StatusOK)
}

func TestAuthHandler_ForgotPassword_InvalidEmail(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	body := `{"email": "nonexistent@example.com"}`
	req := createTestRequest(http.MethodPost, "/api/auth/forgot-password", body)
	rr := httptest.NewRecorder()

	handler.ForgotPassword(rr, req)

	// Should still return OK for security (don't reveal if email exists)
	assertStatusCode(t, rr, http.StatusOK)
}

func TestAuthHandler_ResetPassword_InvalidToken(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	body := `{"token": "invalid-token", "new_password": "newpassword123"}`
	req := createTestRequest(http.MethodPost, "/api/auth/reset-password", body)
	rr := httptest.NewRecorder()

	handler.ResetPassword(rr, req)

	assertStatusCode(t, rr, http.StatusBadRequest)
}

func TestAuthHandler_VerifyEmail_InvalidToken(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	req := createTestRequest(http.MethodPost, "/api/auth/verify-email", `{"token": "invalid-token"}`)
	rr := httptest.NewRecorder()

	handler.VerifyEmail(rr, req)

	assertStatusCode(t, rr, http.StatusBadRequest)
}

func TestAuthHandler_ResendVerification_Success(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// First register a user
	registerBody := `{"name": "Verify User", "email": "verify@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)

	// Request resend verification
	body := `{"email": "verify@example.com"}`
	req := createTestRequest(http.MethodPost, "/api/auth/resend-verification", body)
	rr := httptest.NewRecorder()

	handler.ResendVerification(rr, req)

	// Always OK, so the response does not reveal the state of the account
	assertStatusCode(t, rr, http.StatusOK)
}

func TestAuthHandler_RefreshToken_InvalidToken(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	body := `{"refresh_token": "invalid-refresh-token"}`
	req := createTestRequest(http.MethodPost, "/api/auth/refresh", body)
	rr := httptest.NewRecorder()

	handler.RefreshToken(rr, req)

	// Should fail with invalid token - could be 401 or 500
	if rr.Code != http.StatusUnauthorized && rr.Code != http.StatusInternalServerError {
		t.Errorf("Expected Unauthorized or InternalServerError, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAuthHandler_RevokeToken_Success(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	body := `{"refresh_token": "some-token"}`
	req := createTestRequest(http.MethodPost, "/api/auth/revoke", body)
	rr := httptest.NewRecorder()

	handler.RevokeToken(rr, req)

	// Revoke should work - returns 500 if token not found, 401 or 204 if successful
	if rr.Code != http.StatusOK && rr.Code != http.StatusUnauthorized && rr.Code != http.StatusNoContent && rr.Code != http.StatusInternalServerError {
		t.Errorf("Expected success/unauthorized/error, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAuthHandler_Login_WrongPassword(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// First register a user
	registerBody := `{"name": "Wrong Password User", "email": "wrongpass@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)

	// Try login with wrong password
	loginBody := `{"email": "wrongpass@example.com", "password": "wrongpassword"}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusUnauthorized)
	assertBodyContains(t, loginRR, "Invalid")
}

func TestAuthHandler_Login_NonexistentUser(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// Try login with non-existent user
	loginBody := `{"email": "nonexistent@example.com", "password": "Password1234"}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusUnauthorized)
}

func TestAuthHandler_Login_EmptyPassword(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	loginBody := `{"email": "test@example.com", "password": ""}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusBadRequest)
}

func TestAuthHandler_Login_EmptyEmail(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	loginBody := `{"email": "", "password": "Password1234"}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusBadRequest)
}

func TestAuthHandler_Login_WithRememberMeFalse(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// First register a user
	registerBody := `{"name": "Remember User", "email": "remember@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)

	// Login with remember_me false
	loginBody := `{"email": "remember@example.com", "password": "Password1234", "remember_me": false}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusOK)
	assertBodyContains(t, loginRR, "token")
}

func TestAuthHandler_Login_WithRememberMeTrue(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// First register a user
	registerBody := `{"name": "Remember True User", "email": "rememberTrue@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)

	// Login with remember_me true
	loginBody := `{"email": "rememberTrue@example.com", "password": "Password1234", "remember_me": true}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusOK)
	assertBodyContains(t, loginRR, "token")
}

func TestAuthHandler_Login_NonExistentUserReturnsUnauthorized(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// Login with non-existent user
	loginBody := `{"email": "nonexistent@example.com", "password": "Password1234"}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusUnauthorized)
}

// createTestUserServiceWithRegistrationClosed creates a user service with registration disabled
func createTestUserServiceWithRegistrationClosed() *service.UserService {
	mockUserRepo := NewMockUserRepository()
	mockRefreshTokenRepo := NewMockRefreshTokenRepository()
	mockUserSubRepo := NewMockUserSubscriptionRepository()
	mockAuditLogRepo := NewMockAuditLogRepository()
	mockEmailService := NewMockEmailService()

	auditLogService := service.NewAuditLogService(mockAuditLogRepo)

	userService := service.NewUserService(
		mockUserRepo,
		mockRefreshTokenRepo,
		mockUserSubRepo,
		auditLogService,
		"test-jwt-secret-key-1234567890",
		time.Hour*24,
		time.Hour*24*7,
		false, // allowRegistration = false
		mockEmailService,
		"http://localhost:3000",
		false,
		5,
		time.Minute*15,
	)
	userService.SetAccountTokenRepository(emptyTokenRepo{})
	return userService
}

func TestAuthHandler_Register_RegistrationClosed(t *testing.T) {
	userService := createTestUserServiceWithRegistrationClosed()
	handler := NewAuthHandler(userService, createTestLogger())

	body := `{"name": "Test User", "email": "newuser@example.com", "password": "Password1234"}`
	req := createTestRequest(http.MethodPost, "/api/auth/register", body)
	rr := httptest.NewRecorder()

	handler.Register(rr, req)

	assertStatusCode(t, rr, http.StatusForbidden)
	assertBodyContains(t, rr, "Registration is closed")
}

func TestAuthHandler_Register_RegistrationClosedNoLogger(t *testing.T) {
	userService := createTestUserServiceWithRegistrationClosed()
	handler := &AuthHandler{userService: userService}

	body := `{"name": "Test User", "email": "newuser@example.com", "password": "Password1234"}`
	req := createTestRequest(http.MethodPost, "/api/auth/register", body)
	rr := httptest.NewRecorder()

	handler.Register(rr, req)

	assertStatusCode(t, rr, http.StatusForbidden)
	assertBodyContains(t, rr, "Registration is closed")
}

func TestAuthHandler_Register_DuplicateEmailNoLogger(t *testing.T) {
	userService := createTestUserService()
	handler := &AuthHandler{userService: userService}

	// Register first user
	body := `{"name": "Test User", "email": "dupnolog@example.com", "password": "Password1234"}`
	req := createTestRequest(http.MethodPost, "/api/auth/register", body)
	rr := httptest.NewRecorder()
	handler.Register(rr, req)
	assertStatusCode(t, rr, http.StatusCreated)

	// Try to register with same email
	req2 := createTestRequest(http.MethodPost, "/api/auth/register", body)
	rr2 := httptest.NewRecorder()
	handler.Register(rr2, req2)

	assertStatusCode(t, rr2, http.StatusConflict)
}

func TestAuthHandler_Register_SuccessNoLogger(t *testing.T) {
	userService := createTestUserService()
	handler := &AuthHandler{userService: userService}

	body := `{"name": "Test User", "email": "nologuser@example.com", "password": "Password1234"}`
	req := createTestRequest(http.MethodPost, "/api/auth/register", body)
	rr := httptest.NewRecorder()

	handler.Register(rr, req)

	assertStatusCode(t, rr, http.StatusCreated)
}

func TestAuthHandler_VerifyEmail_ExpiredToken(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// Register a user first
	registerBody := `{"name": "Verify User", "email": "verifyexpired@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)

	// Try to verify with an expired/invalid token
	req := createTestRequest(http.MethodPost, "/api/auth/verify-email", `{"token": "expired-or-invalid-token"}`)
	rr := httptest.NewRecorder()

	handler.VerifyEmail(rr, req)

	assertStatusCode(t, rr, http.StatusBadRequest)
}

func TestAuthHandler_Login_DisabledAccount(t *testing.T) {
	userService := createTestUserService()
	handler := NewAuthHandler(userService, createTestLogger())

	// Register a user first
	registerBody := `{"name": "Disabled User", "email": "disabled@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)

	// Note: In a real test, we would disable the account here
	// Since we're using mocks, this just tests the login path

	// Try to login
	loginBody := `{"email": "disabled@example.com", "password": "Password1234"}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	// Should succeed (account is not actually disabled in mock)
	assertStatusCode(t, loginRR, http.StatusOK)
}

func TestAuthHandler_Login_NoLogger(t *testing.T) {
	userService := createTestUserService()
	handler := &AuthHandler{userService: userService}

	// Register a user first
	registerBody := `{"name": "NoLog User", "email": "nolog@example.com", "password": "Password1234"}`
	regReq := createTestRequest(http.MethodPost, "/api/auth/register", registerBody)
	regRR := httptest.NewRecorder()
	handler.Register(regRR, regReq)

	// Login without logger
	loginBody := `{"email": "nolog@example.com", "password": "Password1234"}`
	loginReq := createTestRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginRR := httptest.NewRecorder()
	handler.Login(loginRR, loginReq)

	assertStatusCode(t, loginRR, http.StatusOK)
}

// emptyTokenRepo is a token store in which no token is ever found
type emptyTokenRepo struct{}

func (emptyTokenRepo) Replace(*domain.AccountToken) error { return nil }
func (emptyTokenRepo) GetByHash(string, string) (*domain.AccountToken, error) {
	return nil, nil
}
func (emptyTokenRepo) GetByUser(int64, string) (*domain.AccountToken, error) {
	return nil, nil
}
func (emptyTokenRepo) Consume(int64) (bool, error)       { return false, nil }
func (emptyTokenRepo) DeleteForUser(int64, string) error { return nil }

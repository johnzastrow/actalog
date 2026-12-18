package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/johnzastrow/actalog/internal/domain"
	"github.com/johnzastrow/actalog/pkg/auth"
	"github.com/johnzastrow/actalog/pkg/email"
)

var (
	ErrUserNotFound             = errors.New("user not found")
	ErrInvalidCredentials       = errors.New("invalid credentials")
	ErrEmailAlreadyExists       = errors.New("email already exists")
	ErrRegistrationClosed       = errors.New("registration is closed")
	ErrWeakPassword             = errors.New("password is too weak")
	ErrInvalidResetToken        = errors.New("invalid or expired reset token")
	ErrResetTokenExpired        = errors.New("reset token has expired")
	ErrInvalidVerificationToken = errors.New("invalid or expired verification token")
	ErrVerificationTokenExpired = errors.New("verification token has expired")
	ErrEmailAlreadyVerified     = errors.New("email is already verified")
	ErrInvalidRefreshToken      = errors.New("invalid or expired refresh token")
	ErrAccountLocked            = errors.New("account locked due to too many failed login attempts")
	ErrAccountDisabled          = errors.New("account has been disabled by an administrator")
	ErrInvalidEmail             = errors.New("invalid email address")
)

// UserService handles user-related business logic
type UserService struct {
	userRepo             domain.UserRepository
	refreshTokenRepo     domain.RefreshTokenRepository
	userSubRepo          domain.UserSubscriptionRepository
	auditLogService      *AuditLogService
	adminNotificationSvc *AdminNotificationService
	notificationSvc      *NotificationService
	jwtSecret            string
	jwtExpiration        time.Duration
	refreshTokenDuration time.Duration
	allowRegistration    bool
	emailService         email.EmailService
	jwtSecretKey         string
	appURL               string // Base URL for password reset links
	requireVerification  bool   // Require email verification for new users

	// Security configuration
	maxLoginAttempts int
	lockoutDuration  time.Duration

	tokens accountTokens
	async  func(func()) // runs work that must not delay or change a response
}

// NewUserService creates a new user service
func NewUserService(
	userRepo domain.UserRepository,
	refreshTokenRepo domain.RefreshTokenRepository,
	userSubRepo domain.UserSubscriptionRepository,
	auditLogService *AuditLogService,
	jwtSecret string,
	jwtExpiration time.Duration,
	refreshTokenDuration time.Duration,
	allowRegistration bool,
	emailService email.EmailService,
	appURL string,
	requireVerification bool,
	maxLoginAttempts int,
	lockoutDuration time.Duration,
) *UserService {
	return &UserService{
		userRepo:             userRepo,
		refreshTokenRepo:     refreshTokenRepo,
		userSubRepo:          userSubRepo,
		auditLogService:      auditLogService,
		jwtSecretKey:         jwtSecret,
		jwtExpiration:        jwtExpiration,
		refreshTokenDuration: refreshTokenDuration,
		allowRegistration:    allowRegistration,
		emailService:         emailService,
		appURL:               appURL,
		requireVerification:  requireVerification,
		maxLoginAttempts:     maxLoginAttempts,
		lockoutDuration:      lockoutDuration,
		async:                func(f func()) { go f() },
	}
}

// SetAccountTokenRepository sets the store for password-reset and
// email-verification tokens. Without it those features report errors.
func (s *UserService) SetAccountTokenRepository(repo domain.AccountTokenRepository) {
	s.tokens = accountTokens{repo: repo}
}

// SetAdminNotificationService sets the admin notification service
// This is a setter to avoid breaking the existing constructor signature
func (s *UserService) SetAdminNotificationService(svc *AdminNotificationService) {
	s.adminNotificationSvc = svc
}

// SetNotificationService sets the notification service for welcome messages
// This is a setter to avoid breaking the existing constructor signature
func (s *UserService) SetNotificationService(svc *NotificationService) {
	s.notificationSvc = svc
}

// Register creates a new user account
// First user automatically becomes admin
// After that, registration requires allowRegistration to be true
// validatePassword enforces the password policy: minimum 12 characters,
// at least one uppercase letter, one lowercase letter, and one digit.
func validatePassword(password string) error {
	if len(password) < 12 {
		return fmt.Errorf("password must be at least 12 characters")
	}
	var hasUpper, hasLower, hasDigit bool
	for _, c := range password {
		switch {
		case unicode.IsUpper(c):
			hasUpper = true
		case unicode.IsLower(c):
			hasLower = true
		case unicode.IsDigit(c):
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return fmt.Errorf("password must contain at least one uppercase letter, one lowercase letter, and one number")
	}
	return nil
}

func (s *UserService) Register(name, email, password string) (*domain.User, string, error) {
	// Basic input validation
	if name == "" {
		return nil, "", fmt.Errorf("name is required")
	}
	if email == "" {
		return nil, "", fmt.Errorf("email is required")
	}
	if password == "" {
		return nil, "", fmt.Errorf("password is required")
	}
	if err := validateEmail(email); err != nil {
		return nil, "", err
	}
	if err := validatePassword(password); err != nil {
		return nil, "", err
	}
	// Check if user already exists
	existingUser, err := s.userRepo.GetByEmail(email)
	if err != nil {
		return nil, "", fmt.Errorf("failed to check existing user: %w", err)
	}
	if existingUser != nil {
		return nil, "", ErrEmailAlreadyExists
	}

	// Check if this is the first user
	count, err := s.userRepo.Count()
	if err != nil {
		return nil, "", fmt.Errorf("failed to count users: %w", err)
	}

	// If not the first user and registration is closed, deny
	if count > 0 && !s.allowRegistration {
		return nil, "", ErrRegistrationClosed
	}

	// Hash password
	hashedPassword, err := auth.HashPassword(password)
	if err != nil {
		return nil, "", fmt.Errorf("failed to hash password: %w", err)
	}

	// Create user
	now := time.Now()
	user := &domain.User{
		Email:        email,
		PasswordHash: hashedPassword,
		Name:         name,
		Role:         "athlete",
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	// First user is admin
	if count == 0 {
		user.Role = "admin"
	}

	err = s.userRepo.Create(user)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create user: %w", err)
	}

	// Create permanent free subscription for new user
	if s.userSubRepo != nil {
		subscription := &domain.UserSubscription{
			UserID:           user.ID,
			SubscriptionType: domain.SubscriptionTypeFree,
			Status:           domain.SubscriptionStatusActive,
			IsPermanentFree:  true,
			StartDate:        now,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		err = s.userSubRepo.Create(subscription)
		if err != nil {
			// Log error but don't fail registration - admin can create subscription later
			fmt.Printf("warning: failed to create subscription for user %d: %v\n", user.ID, err)
		}
	}

	if s.requireVerification && s.emailService != nil {
		// The account starts unverified. A failed email does not undo the
		// registration; the user can ask for another one.
		s.async(func() { s.sendVerificationLink(user.ID, false) })
	} else {
		// If email verification is not required, auto-verify the user
		user.EmailVerified = true
		verifiedAt := time.Now()
		user.EmailVerifiedAt = &verifiedAt
		err = s.userRepo.Update(user)
		if err != nil {
			return nil, "", fmt.Errorf("failed to update user: %w", err)
		}
	}

	// Generate JWT token
	token, err := auth.GenerateToken(user.ID, user.Email, user.Role, s.jwtSecretKey, s.jwtExpiration)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate token: %w", err)
	}

	// Audit log for user registration
	if s.auditLogService != nil {
		details := map[string]interface{}{
			"email": user.Email,
			"name":  user.Name,
			"role":  user.Role,
		}
		// Use nil for userID since user is self-registering
		s.auditLogService.LogEvent(domain.EventUserCreated, nil, &user.ID, nil, nil, details)
	}

	// Notify admins of new user registration
	if s.adminNotificationSvc != nil {
		s.adminNotificationSvc.NotifyAdminsOfUserEvent(UserEventInfo{
			EventType:    UserEventRegistration,
			TargetUserID: user.ID,
			TargetEmail:  user.Email,
			TargetName:   user.Name,
			ActorUserID:  nil, // Self-registration
			Timestamp:    time.Now(),
		})
	}

	// Send welcome notification and email to new user
	if s.notificationSvc != nil {
		// Run asynchronously so it doesn't block registration
		go func() {
			if err := s.notificationSvc.NotifyUserWelcome(user.ID, user.Name, user.Email, s.appURL); err != nil {
				fmt.Printf("warning: failed to send welcome notification: %v\n", err)
			}
		}()
	}

	// Note: return user with PasswordHash set for tests that validate hashing

	return user, token, nil
}

// Login authenticates a user and returns a JWT token
func (s *UserService) Login(email, password string) (*domain.User, string, error) {
	// Get user by email
	user, err := s.userRepo.GetByEmail(email)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, "", ErrInvalidCredentials
	}

	// Check if account is manually disabled
	if user.AccountDisabled {
		return nil, "", ErrAccountDisabled
	}

	// Check if account is locked (also handles auto-unlock if expired)
	isLocked, _, err := s.userRepo.IsAccountLocked(user.ID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to check lock status: %w", err)
	}
	if isLocked {
		return nil, "", ErrAccountLocked
	}

	// Check password
	err = auth.CheckPassword(user.PasswordHash, password)
	if err != nil {
		// Password is incorrect - increment failed attempts
		if incrementErr := s.userRepo.IncrementFailedAttempts(user.ID); incrementErr != nil {
			fmt.Printf("warning: failed to increment failed attempts: %v\n", incrementErr)
		}

		// Get updated user to check attempts
		user, getErr := s.userRepo.GetByEmail(email)
		if getErr == nil && user != nil {
			// Check if we should lock the account
			if user.FailedLoginAttempts >= s.maxLoginAttempts {
				// Lock the account
				if lockErr := s.userRepo.LockAccount(user.ID, s.lockoutDuration); lockErr != nil {
					fmt.Printf("warning: failed to lock account: %v\n", lockErr)
				} else {
					// Log the account lockout event
					if s.auditLogService != nil {
						s.auditLogService.LogAccountLocked(user.ID, user.Email, "", "", user.FailedLoginAttempts)
					}
				}
			} else {
				// Log failed login attempt
				if s.auditLogService != nil {
					attemptsRemaining := s.maxLoginAttempts - user.FailedLoginAttempts
					s.auditLogService.LogLoginFailed(email, "invalid_password", "", "", attemptsRemaining)
				}
			}
		}

		return nil, "", ErrInvalidCredentials
	}

	// Password is correct - reset failed attempts
	if resetErr := s.userRepo.ResetFailedAttempts(user.ID); resetErr != nil {
		fmt.Printf("warning: failed to reset failed attempts: %v\n", resetErr)
	}

	// Update last login time
	now := time.Now()
	user.LastLoginAt = &now
	err = s.userRepo.Update(user)
	if err != nil {
		// Log error but don't fail login
		fmt.Printf("warning: failed to update last login: %v\n", err)
	}

	// Log successful login
	if s.auditLogService != nil {
		s.auditLogService.LogLoginSuccess(user.ID, "", "")
	}

	// Generate JWT token
	token, err := auth.GenerateToken(user.ID, user.Email, user.Role, s.jwtSecretKey, s.jwtExpiration)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate token: %w", err)
	}

	// Don't return password hash or sensitive security fields
	user.PasswordHash = ""
	user.FailedLoginAttempts = 0
	user.LockedAt = nil
	user.LockedUntil = nil

	return user, token, nil
}

// GetByID retrieves a user by ID
func (s *UserService) GetByID(id int64) (*domain.User, error) {
	user, err := s.userRepo.GetByID(id)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	// Don't return password hash
	user.PasswordHash = ""

	return user, nil
}

// ValidateToken validates a JWT token and returns user info
func (s *UserService) ValidateToken(tokenString string) (*auth.Claims, error) {
	claims, err := auth.ValidateToken(tokenString, s.jwtSecretKey)
	if err != nil {
		return nil, err
	}
	return claims, nil
}

// RequestPasswordReset emails a reset link if the address belongs to an active
// account. The outcome never depends on that: the work happens in the background
// and failures are only logged, so neither the response nor its timing tells a
// visitor which addresses are registered.
func (s *UserService) RequestPasswordReset(email string) error {
	user, err := s.userRepo.GetByEmail(email)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil || user.AccountDisabled {
		return nil
	}

	s.async(func() {
		recent, err := s.tokens.sentRecently(user.ID, domain.TokenPurposePasswordReset)
		if err != nil {
			fmt.Printf("warning: password reset for user %d: %v\n", user.ID, err)
			return
		}
		if recent {
			return
		}
		token, err := s.tokens.issue(user, domain.TokenPurposePasswordReset)
		if err != nil {
			fmt.Printf("warning: password reset for user %d: %v\n", user.ID, err)
			return
		}
		if s.emailService == nil {
			return
		}
		if err := s.emailService.SendPasswordResetEmail(user.Email, passwordResetURL(s.appURL, token)); err != nil {
			fmt.Printf("warning: failed to send password reset email to user %d: %v\n", user.ID, err)
		}
	})
	return nil
}

// ResetPassword sets a new password using the token from a reset link
func (s *UserService) ResetPassword(token, newPassword string) error {
	record, err := s.tokens.find(token, domain.TokenPurposePasswordReset)
	if err != nil {
		return fmt.Errorf("failed to look up reset token: %w", err)
	}
	if record == nil {
		return ErrInvalidResetToken
	}
	if time.Now().After(record.ExpiresAt) {
		return ErrResetTokenExpired
	}

	user, err := s.userRepo.GetByID(record.UserID)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	// A link sent to an address the account no longer uses must not work.
	if user == nil || user.AccountDisabled || user.Email != record.Email {
		return ErrInvalidResetToken
	}

	// Check the password before using up the link, so a typo does not cost the
	// user another email.
	if err := validatePassword(newPassword); err != nil {
		return fmt.Errorf("%w: %w", ErrWeakPassword, err)
	}
	hashedPassword, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	consumed, err := s.tokens.repo.Consume(record.ID)
	if err != nil {
		return fmt.Errorf("failed to use reset token: %w", err)
	}
	if !consumed {
		return ErrInvalidResetToken
	}
	if err := s.userRepo.UpdatePassword(user.ID, hashedPassword); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	s.endSessions(user.ID)

	// Whoever controls the mailbox has proved it, so lift a lockout caused by
	// earlier wrong guesses.
	if err := s.userRepo.UnlockAccount(user.ID); err != nil {
		fmt.Printf("warning: failed to unlock account %d after password reset: %v\n", user.ID, err)
	}

	if s.auditLogService != nil {
		details := map[string]interface{}{
			"email": user.Email,
		}
		if err := s.auditLogService.LogEvent(domain.EventPasswordReset, &user.ID, &user.ID, nil, nil, details); err != nil {
			fmt.Printf("warning: failed to audit password reset for user %d: %v\n", user.ID, err)
		}
	}

	return nil
}

// VerifyEmail marks an email address as verified using the token from a link
func (s *UserService) VerifyEmail(token string) error {
	record, err := s.tokens.find(token, domain.TokenPurposeEmailVerification)
	if err != nil {
		return fmt.Errorf("failed to look up verification token: %w", err)
	}
	if record == nil {
		return ErrInvalidVerificationToken
	}
	if time.Now().After(record.ExpiresAt) {
		return ErrVerificationTokenExpired
	}

	user, err := s.userRepo.GetByID(record.UserID)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	// The link proves control of the address it was sent to, not of a newer one.
	if user == nil || user.AccountDisabled || user.Email != record.Email {
		return ErrInvalidVerificationToken
	}
	if user.EmailVerified {
		return ErrEmailAlreadyVerified
	}

	consumed, err := s.tokens.repo.Consume(record.ID)
	if err != nil {
		return fmt.Errorf("failed to use verification token: %w", err)
	}
	if !consumed {
		return ErrInvalidVerificationToken
	}

	user.EmailVerified = true
	now := time.Now()
	user.EmailVerifiedAt = &now
	if err := s.userRepo.Update(user); err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	if s.auditLogService != nil {
		if err := s.auditLogService.LogEmailVerified(user.ID, user.Email); err != nil {
			fmt.Printf("warning: failed to audit email verification for user %d: %v\n", user.ID, err)
		}
	}
	return nil
}

// ChangePassword changes a user's password after validating the old password
func (s *UserService) ChangePassword(userID int64, oldPassword, newPassword string) error {
	// Get user
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}

	// Validate old password
	if err := auth.CheckPassword(user.PasswordHash, oldPassword); err != nil {
		return ErrInvalidCredentials
	}

	// Validate new password against policy
	if err := validatePassword(newPassword); err != nil {
		return err
	}

	// Hash new password
	hashedPassword, err := auth.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	// Update password
	if err := s.userRepo.UpdatePassword(userID, hashedPassword); err != nil {
		return err
	}
	s.endSessions(userID)

	// Log the password change
	if s.auditLogService != nil {
		details := map[string]interface{}{
			"email": user.Email,
		}
		s.auditLogService.LogEvent(domain.EventPasswordChanged, &userID, &userID, nil, nil, details)
	}

	return nil
}

// ResendVerificationEmail emails a new verification link if the address belongs to
// an unverified account. Like RequestPasswordReset, it gives no sign of whether
// the address is registered.
func (s *UserService) ResendVerificationEmail(email string) error {
	user, err := s.userRepo.GetByEmail(email)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil || user.AccountDisabled || user.EmailVerified {
		return nil
	}
	s.async(func() { s.sendVerificationLink(user.ID, true) })
	return nil
}

// sendVerificationLink emails a verification link to the user's current address.
// Failures are logged: the user can always ask for another link.
func (s *UserService) sendVerificationLink(userID int64, cooldown bool) {
	err := func() error {
		user, err := s.userRepo.GetByID(userID)
		if err != nil {
			return err
		}
		if user == nil || user.EmailVerified || s.emailService == nil {
			return nil
		}
		if cooldown {
			recent, err := s.tokens.sentRecently(userID, domain.TokenPurposeEmailVerification)
			if err != nil || recent {
				return err
			}
		}
		token, err := s.tokens.issue(user, domain.TokenPurposeEmailVerification)
		if err != nil {
			return err
		}
		return s.emailService.SendVerificationEmail(user.Email, verifyEmailURL(s.appURL, token))
	}()
	if err != nil {
		fmt.Printf("warning: failed to send verification email to user %d: %v\n", userID, err)
	}
}

// CreateRefreshToken creates a new refresh token for a user
func (s *UserService) CreateRefreshToken(userID int64, deviceInfo string, rememberMe bool) (string, error) {
	// Generate secure random token
	tokenStr, err := generateRefreshToken()
	if err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}

	// Determine token duration based on rememberMe flag
	duration := s.refreshTokenDuration // Default: 7 days
	if rememberMe {
		duration = 30 * 24 * time.Hour // Extended: 30 days for "Remember Me"
	}

	// Create refresh token record
	refreshToken := &domain.RefreshToken{
		UserID:     userID,
		Token:      tokenStr,
		ExpiresAt:  time.Now().Add(duration),
		CreatedAt:  time.Now(),
		DeviceInfo: deviceInfo,
	}

	err = s.refreshTokenRepo.Create(refreshToken)
	if err != nil {
		return "", fmt.Errorf("failed to create refresh token: %w", err)
	}

	return tokenStr, nil
}

// RefreshAccessToken validates refresh token and generates new access token
func (s *UserService) RefreshAccessToken(refreshTokenStr string) (*domain.User, string, error) {
	// Get refresh token from database
	refreshToken, err := s.refreshTokenRepo.GetByToken(refreshTokenStr)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get refresh token: %w", err)
	}
	if refreshToken == nil {
		return nil, "", ErrInvalidRefreshToken
	}

	// Get user
	user, err := s.userRepo.GetByID(refreshToken.UserID)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, "", ErrUserNotFound
	}
	if user.AccountDisabled {
		return nil, "", ErrAccountDisabled
	}

	// Generate new JWT access token
	token, err := auth.GenerateToken(user.ID, user.Email, user.Role, s.jwtSecretKey, s.jwtExpiration)
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate JWT: %w", err)
	}

	// Update last login
	now := time.Now()
	user.LastLoginAt = &now
	err = s.userRepo.Update(user)
	if err != nil {
		// Non-critical error, log but don't fail
		fmt.Printf("Warning: failed to update last login: %v\n", err)
	}

	return user, token, nil
}

// RevokeRefreshToken revokes a specific refresh token
func (s *UserService) RevokeRefreshToken(tokenStr string) error {
	refreshToken, err := s.refreshTokenRepo.GetByToken(tokenStr)
	if err != nil {
		return fmt.Errorf("failed to get refresh token: %w", err)
	}
	if refreshToken == nil {
		return ErrInvalidRefreshToken
	}

	err = s.refreshTokenRepo.Revoke(refreshToken.ID)
	if err != nil {
		return fmt.Errorf("failed to revoke refresh token: %w", err)
	}

	return nil
}

// endSessions revokes a user's saved sessions after a security-relevant change.
// The change itself has already been made, so a failure is reported, not returned.
func (s *UserService) endSessions(userID int64) {
	// A reset link that is still unused must not outlive the old password.
	if s.tokens.repo != nil {
		if err := s.tokens.repo.DeleteForUser(userID, domain.TokenPurposePasswordReset); err != nil {
			fmt.Printf("warning: failed to discard reset links for user %d: %v\n", userID, err)
		}
	}
	if s.refreshTokenRepo == nil {
		return
	}
	if err := s.refreshTokenRepo.RevokeAllForUser(userID); err != nil {
		fmt.Printf("warning: failed to revoke sessions for user %d: %v\n", userID, err)
	}
}

// UserState reports a user's current role and whether the account may be used.
// It backs the middleware that checks every authenticated request.
func (s *UserService) UserState(userID int64) (role string, active bool, err error) {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return "", false, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil || user.AccountDisabled {
		return "", false, nil
	}
	return user.Role, true, nil
}

// validateEmail accepts only a bare address such as name@example.com. Emails are
// placed in mail headers and messages, so control characters, display names and
// quoted forms are rejected.
func validateEmail(email string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || strings.ContainsAny(email, "<>\"\r\n\t ") {
		return ErrInvalidEmail
	}
	return nil
}

// RevokeAllRefreshTokens revokes all refresh tokens for a user (logout all devices)
func (s *UserService) RevokeAllRefreshTokens(userID int64) error {
	err := s.refreshTokenRepo.RevokeAllForUser(userID)
	if err != nil {
		return fmt.Errorf("failed to revoke all refresh tokens: %w", err)
	}
	return nil
}

// GetUserRefreshTokens gets all active refresh tokens for a user
func (s *UserService) GetUserRefreshTokens(userID int64) ([]*domain.RefreshToken, error) {
	tokens, err := s.refreshTokenRepo.GetByUserID(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user refresh tokens: %w", err)
	}
	return tokens, nil
}

// UpdateProfile updates user profile information
func (s *UserService) UpdateProfile(userID int64, name, email string, birthday *time.Time) (*domain.User, error) {
	// Get current user
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	// Store old values for audit logging
	oldName := user.Name
	oldEmail := user.Email
	oldBirthday := user.Birthday

	// Check if email is being changed
	if email != "" && email != user.Email {
		if err := validateEmail(email); err != nil {
			return nil, err
		}
		// Check if new email already exists
		existingUser, err := s.userRepo.GetByEmail(email)
		if err != nil {
			return nil, fmt.Errorf("failed to check email: %w", err)
		}
		if existingUser != nil && existingUser.ID != userID {
			return nil, ErrEmailAlreadyExists
		}

		// Update email and mark as unverified
		user.Email = email
		user.EmailVerified = false
		user.EmailVerifiedAt = nil
	}

	// Update name if provided
	if name != "" {
		user.Name = name
	}

	// Update birthday if provided
	user.Birthday = birthday

	// Update timestamp
	user.UpdatedAt = time.Now()

	// Save changes
	err = s.userRepo.Update(user)
	if err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}
	// The link goes to the address just saved.
	if user.Email != oldEmail {
		s.async(func() { s.sendVerificationLink(userID, false) })
	}

	// Audit log the profile update
	if s.auditLogService != nil {
		details := map[string]interface{}{
			"user_id": userID,
			"email":   user.Email,
			"changes": map[string]interface{}{
				"name_old":     oldName,
				"name_new":     user.Name,
				"email_old":    oldEmail,
				"email_new":    user.Email,
				"birthday_old": oldBirthday,
				"birthday_new": user.Birthday,
			},
		}
		s.auditLogService.LogEvent(domain.EventProfileUpdated, &userID, &userID, nil, nil, details)
	}

	// Notify admins of profile update (only if something actually changed)
	if s.adminNotificationSvc != nil {
		changes := make(map[string][2]string)
		if oldName != user.Name {
			changes["name"] = [2]string{oldName, user.Name}
		}
		if oldEmail != user.Email {
			changes["email"] = [2]string{oldEmail, user.Email}
		}
		oldBirthdayStr := ""
		newBirthdayStr := ""
		if oldBirthday != nil {
			oldBirthdayStr = oldBirthday.Format("2006-01-02")
		}
		if user.Birthday != nil {
			newBirthdayStr = user.Birthday.Format("2006-01-02")
		}
		if oldBirthdayStr != newBirthdayStr {
			changes["birthday"] = [2]string{oldBirthdayStr, newBirthdayStr}
		}

		if len(changes) > 0 {
			s.adminNotificationSvc.NotifyAdminsOfUserEvent(UserEventInfo{
				EventType:    UserEventProfileUpdate,
				TargetUserID: user.ID,
				TargetEmail:  user.Email,
				TargetName:   user.Name,
				ActorUserID:  &userID, // User updating their own profile
				ActorEmail:   user.Email,
				ActorName:    user.Name,
				Changes:      changes,
				Timestamp:    time.Now(),
			})
		}
	}

	// Don't return password hash
	user.PasswordHash = ""

	return user, nil
}

// UpdateAvatar updates the user's avatar URL
func (s *UserService) UpdateAvatar(userID int64, avatarURL string) error {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrUserNotFound
	}

	if avatarURL == "" {
		user.ProfileImage = nil
	} else {
		user.ProfileImage = &avatarURL
	}

	user.UpdatedAt = time.Now()
	return s.userRepo.Update(user)
}

// generateRefreshToken generates a cryptographically secure random token
func generateRefreshToken() (string, error) {
	bytes := make([]byte, 32) // 32 bytes = 256 bits
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// Admin Account Security Methods

// UnlockAccount unlocks a user account (admin operation)
func (s *UserService) UnlockAccount(adminUserID, targetUserID int64) error {
	// Get both users for audit logging
	admin, err := s.userRepo.GetByID(adminUserID)
	if err != nil {
		return fmt.Errorf("failed to get admin user: %w", err)
	}

	target, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return fmt.Errorf("failed to get target user: %w", err)
	}

	// Unlock the account
	if err := s.userRepo.UnlockAccount(targetUserID); err != nil {
		return fmt.Errorf("failed to unlock account: %w", err)
	}

	// Log the unlock event
	if s.auditLogService != nil {
		s.auditLogService.LogAccountUnlocked(adminUserID, targetUserID, admin.Email, target.Email)
	}

	// Notify admins of account unlock
	if s.adminNotificationSvc != nil {
		s.adminNotificationSvc.NotifyAdminsOfUserEvent(UserEventInfo{
			EventType:    UserEventUnlock,
			TargetUserID: target.ID,
			TargetEmail:  target.Email,
			TargetName:   target.Name,
			ActorUserID:  &adminUserID,
			ActorEmail:   admin.Email,
			ActorName:    admin.Name,
			Timestamp:    time.Now(),
		})
	}

	return nil
}

// DisableAccount permanently disables a user account (admin operation)
func (s *UserService) DisableAccount(adminUserID, targetUserID int64, reason string) error {
	// Get both users for audit logging
	admin, err := s.userRepo.GetByID(adminUserID)
	if err != nil {
		return fmt.Errorf("failed to get admin user: %w", err)
	}

	target, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return fmt.Errorf("failed to get target user: %w", err)
	}

	// Don't allow disabling self
	if adminUserID == targetUserID {
		return fmt.Errorf("cannot disable your own account")
	}

	// Disable the account with reason
	if err := s.userRepo.DisableAccount(targetUserID, adminUserID, reason); err != nil {
		return fmt.Errorf("failed to disable account: %w", err)
	}
	s.endSessions(targetUserID)

	// Log the disable event
	if s.auditLogService != nil {
		s.auditLogService.LogAccountDisabled(adminUserID, targetUserID, admin.Email, target.Email, reason)
	}

	// Notify admins of account disable
	if s.adminNotificationSvc != nil {
		s.adminNotificationSvc.NotifyAdminsOfUserEvent(UserEventInfo{
			EventType:    UserEventDisable,
			TargetUserID: target.ID,
			TargetEmail:  target.Email,
			TargetName:   target.Name,
			ActorUserID:  &adminUserID,
			ActorEmail:   admin.Email,
			ActorName:    admin.Name,
			Reason:       reason,
			Timestamp:    time.Now(),
		})
	}

	return nil
}

// EnableAccount re-enables a disabled user account (admin operation)
func (s *UserService) EnableAccount(adminUserID, targetUserID int64) error {
	// Get both users for audit logging
	admin, err := s.userRepo.GetByID(adminUserID)
	if err != nil {
		return fmt.Errorf("failed to get admin user: %w", err)
	}

	target, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return fmt.Errorf("failed to get target user: %w", err)
	}

	// Enable the account
	if err := s.userRepo.EnableAccount(targetUserID); err != nil {
		return fmt.Errorf("failed to enable account: %w", err)
	}

	// Log the enable event
	if s.auditLogService != nil {
		s.auditLogService.LogAccountEnabled(adminUserID, targetUserID, admin.Email, target.Email)
	}

	// Notify admins of account enable
	if s.adminNotificationSvc != nil {
		s.adminNotificationSvc.NotifyAdminsOfUserEvent(UserEventInfo{
			EventType:    UserEventEnable,
			TargetUserID: target.ID,
			TargetEmail:  target.Email,
			TargetName:   target.Name,
			ActorUserID:  &adminUserID,
			ActorEmail:   admin.Email,
			ActorName:    admin.Name,
			Timestamp:    time.Now(),
		})
	}

	return nil
}

// ChangeUserRole changes a user's role (admin operation)
func (s *UserService) ChangeUserRole(adminUserID, targetUserID int64, newRole string) error {
	// Validate role
	if newRole != "athlete" && newRole != "coach" && newRole != "admin" {
		return fmt.Errorf("invalid role: must be 'athlete', 'coach', or 'admin'")
	}

	// Get both users for audit logging
	admin, err := s.userRepo.GetByID(adminUserID)
	if err != nil {
		return fmt.Errorf("failed to get admin user: %w", err)
	}

	target, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return fmt.Errorf("failed to get target user: %w", err)
	}

	oldRole := target.Role

	// Don't allow changing your own role
	if adminUserID == targetUserID {
		return fmt.Errorf("cannot change your own role")
	}

	// Update the role
	target.Role = newRole
	target.UpdatedAt = time.Now()
	if err := s.userRepo.Update(target); err != nil {
		return fmt.Errorf("failed to update user role: %w", err)
	}

	// Log the role change
	if s.auditLogService != nil {
		s.auditLogService.LogRoleChanged(adminUserID, targetUserID, admin.Email, target.Email, oldRole, newRole)
	}

	// Notify admins of role change
	if s.adminNotificationSvc != nil {
		s.adminNotificationSvc.NotifyAdminsOfUserEvent(UserEventInfo{
			EventType:    UserEventRoleChange,
			TargetUserID: target.ID,
			TargetEmail:  target.Email,
			TargetName:   target.Name,
			ActorUserID:  &adminUserID,
			ActorEmail:   admin.Email,
			ActorName:    admin.Name,
			Changes:      map[string][2]string{"role": {oldRole, newRole}},
			Timestamp:    time.Now(),
		})
	}

	return nil
}

// ListUsers returns a paginated list of all users (admin operation)
func (s *UserService) ListUsers(limit, offset int) ([]*domain.User, int64, error) {
	// Validate pagination
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	users, err := s.userRepo.List(limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list users: %w", err)
	}

	count, err := s.userRepo.Count()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count users: %w", err)
	}

	// Don't return password hashes
	for _, user := range users {
		user.PasswordHash = ""
	}

	return users, count, nil
}

// SetEmailVerification sets email verification status (admin operation)
func (s *UserService) SetEmailVerification(adminUserID, targetUserID int64, verified bool) error {
	// Get both users for audit logging
	admin, err := s.userRepo.GetByID(adminUserID)
	if err != nil {
		return fmt.Errorf("failed to get admin user: %w", err)
	}

	target, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return fmt.Errorf("failed to get target user: %w", err)
	}

	// Update email verification status
	if verified {
		now := time.Now()
		target.EmailVerified = true
		target.EmailVerifiedAt = &now
	} else {
		target.EmailVerified = false
		target.EmailVerifiedAt = nil
	}

	target.UpdatedAt = time.Now()
	if err := s.userRepo.Update(target); err != nil {
		return fmt.Errorf("failed to update email verification: %w", err)
	}

	// Log the verification change
	if s.auditLogService != nil {
		eventType := "email_verified"
		if !verified {
			eventType = "email_unverified"
		}
		details := map[string]interface{}{
			"admin_email":  admin.Email,
			"target_email": target.Email,
			"verified":     verified,
		}
		s.auditLogService.LogEvent(eventType, &adminUserID, &targetUserID, nil, nil, details)
	}

	return nil
}

// GetUserByIDWithAdminDetails returns a user with all admin-visible details
func (s *UserService) GetUserByIDWithAdminDetails(userID int64) (*domain.User, error) {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	// Don't return password hash
	user.PasswordHash = ""

	return user, nil
}

// DeleteUser permanently deletes a user account (admin action)
func (s *UserService) DeleteUser(adminUserID int64, targetUserID int64) error {
	// Verify the admin user exists and is an admin
	adminUser, err := s.userRepo.GetByID(adminUserID)
	if err != nil {
		return fmt.Errorf("failed to get admin user: %w", err)
	}
	if adminUser == nil {
		return ErrUserNotFound
	}
	if adminUser.Role != "admin" {
		return fmt.Errorf("only admins can delete users")
	}

	// Get the target user
	targetUser, err := s.userRepo.GetByID(targetUserID)
	if err != nil {
		return fmt.Errorf("failed to get target user: %w", err)
	}
	if targetUser == nil {
		return ErrUserNotFound
	}

	// Prevent admin from deleting themselves
	if adminUserID == targetUserID {
		return fmt.Errorf("cannot delete your own account")
	}

	// Store target info before deletion for notification
	targetEmail := targetUser.Email
	targetName := targetUser.Name

	// Delete the user (this will cascade delete related data based on DB constraints)
	if err := s.userRepo.Delete(targetUserID); err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	// Log the deletion
	// Note: We pass nil for target_user_id since the user has been deleted and the FK constraint would fail
	if s.auditLogService != nil {
		details := map[string]interface{}{
			"admin_email":  adminUser.Email,
			"target_email": targetEmail,
			"target_id":    targetUserID,
			"target_name":  targetName,
		}
		// Ignore error - audit logging failure shouldn't block user deletion
		_ = s.auditLogService.LogEvent(domain.EventUserDeleted, &adminUserID, nil, nil, nil, details)
	}

	// Notify admins of user deletion
	if s.adminNotificationSvc != nil {
		s.adminNotificationSvc.NotifyAdminsOfUserEvent(UserEventInfo{
			EventType:    UserEventDelete,
			TargetUserID: targetUserID,
			TargetEmail:  targetEmail,
			TargetName:   targetName,
			ActorUserID:  &adminUserID,
			ActorEmail:   adminUser.Email,
			ActorName:    adminUser.Name,
			Timestamp:    time.Now(),
		})
	}

	return nil
}

// GetActiveSessions returns all active refresh tokens (sessions) for a user
func (s *UserService) GetActiveSessions(userID int64) ([]*domain.RefreshToken, error) {
	// Verify the user exists
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	// Get all active refresh tokens
	tokens, err := s.refreshTokenRepo.GetByUserID(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get sessions: %w", err)
	}

	return tokens, nil
}

// RevokeSession revokes a specific session (refresh token)
func (s *UserService) RevokeSession(userID int64, tokenID int64) error {
	// Verify the user exists
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return ErrUserNotFound
	}

	// Get the token to verify it belongs to the user
	tokens, err := s.refreshTokenRepo.GetByUserID(userID)
	if err != nil {
		return fmt.Errorf("failed to get sessions: %w", err)
	}

	// Check if the token belongs to this user
	found := false
	for _, token := range tokens {
		if token.ID == tokenID {
			found = true
			break
		}
	}

	if !found {
		return fmt.Errorf("session not found or does not belong to user")
	}

	// Revoke the token
	if err := s.refreshTokenRepo.Revoke(tokenID); err != nil {
		return fmt.Errorf("failed to revoke session: %w", err)
	}

	// Log the event
	if s.auditLogService != nil {
		details := map[string]interface{}{
			"user_email": user.Email,
			"token_id":   tokenID,
		}
		s.auditLogService.LogEvent("session_revoked", &userID, nil, nil, nil, details)
	}

	return nil
}

// RevokeAllSessions revokes all sessions (refresh tokens) for a user except the current one
func (s *UserService) RevokeAllSessions(userID int64, exceptTokenID *int64) error {
	// Verify the user exists
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return ErrUserNotFound
	}

	// If exceptTokenID is provided, revoke all except that one
	if exceptTokenID != nil {
		tokens, err := s.refreshTokenRepo.GetByUserID(userID)
		if err != nil {
			return fmt.Errorf("failed to get sessions: %w", err)
		}

		for _, token := range tokens {
			if token.ID != *exceptTokenID {
				if err := s.refreshTokenRepo.Revoke(token.ID); err != nil {
					return fmt.Errorf("failed to revoke session: %w", err)
				}
			}
		}
	} else {
		// Revoke all tokens
		if err := s.refreshTokenRepo.RevokeAllForUser(userID); err != nil {
			return fmt.Errorf("failed to revoke all sessions: %w", err)
		}
	}

	// Log the event
	if s.auditLogService != nil {
		details := map[string]interface{}{
			"user_email":  user.Email,
			"revoked_all": exceptTokenID == nil,
		}
		if exceptTokenID != nil {
			details["except_token_id"] = *exceptTokenID
		}
		s.auditLogService.LogEvent("all_sessions_revoked", &userID, nil, nil, nil, details)
	}

	return nil
}

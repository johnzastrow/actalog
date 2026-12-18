package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/johnzastrow/actalog/internal/domain"
)

const (
	passwordResetTTL     = 1 * time.Hour
	emailVerificationTTL = 24 * time.Hour

	// emailLinkCooldown is the shortest time between two links of one kind that
	// anonymous requests can send to an account, so that nobody can flood an inbox.
	emailLinkCooldown = 1 * time.Minute
)

var errNoTokenStore = errors.New("account token storage is not configured")

// accountTokens issues and checks the tokens behind emailed links
type accountTokens struct {
	repo domain.AccountTokenRepository
}

func hashAccountToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// issue creates a token for the user's current email and returns it. Only its
// hash is stored, and any earlier token for the purpose stops working.
func (a accountTokens) issue(user *domain.User, purpose string) (string, error) {
	if a.repo == nil {
		return "", errNoTokenStore
	}
	raw := make([]byte, 32) // 256 bits
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("failed to generate token: %w", err)
	}
	token := hex.EncodeToString(raw)

	ttl := passwordResetTTL
	if purpose == domain.TokenPurposeEmailVerification {
		ttl = emailVerificationTTL
	}
	now := time.Now()
	if err := a.repo.Replace(&domain.AccountToken{
		UserID:    user.ID,
		Purpose:   purpose,
		TokenHash: hashAccountToken(token),
		Email:     user.Email,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}); err != nil {
		return "", err
	}
	return token, nil
}

// find looks up a token. It returns nil for an unknown one; the caller checks expiry.
func (a accountTokens) find(token, purpose string) (*domain.AccountToken, error) {
	if a.repo == nil {
		return nil, errNoTokenStore
	}
	return a.repo.GetByHash(purpose, hashAccountToken(token))
}

// sentRecently reports whether a link of this kind was sent within the cooldown
func (a accountTokens) sentRecently(userID int64, purpose string) (bool, error) {
	if a.repo == nil {
		return false, errNoTokenStore
	}
	token, err := a.repo.GetByUser(userID, purpose)
	if err != nil || token == nil {
		return false, err
	}
	return time.Since(token.CreatedAt) < emailLinkCooldown, nil
}

// The token goes in the URL fragment, which browsers never send to a server, so
// it stays out of access logs, proxies and Referer headers.

func passwordResetURL(appURL, token string) string {
	return strings.TrimRight(appURL, "/") + "/reset-password#token=" + token
}

func verifyEmailURL(appURL, token string) string {
	return strings.TrimRight(appURL, "/") + "/verify-email#token=" + token
}

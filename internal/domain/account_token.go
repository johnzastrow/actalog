package domain

import "time"

// Purposes of an AccountToken.
const (
	TokenPurposePasswordReset     = "password_reset"
	TokenPurposeEmailVerification = "email_verification" //nolint:gosec // G101: a label, not a credential
)

// AccountToken is a single-use token sent to a user by email. Only a hash of the
// token is stored, so a copy of the database cannot be used to take over accounts.
type AccountToken struct {
	ID        int64
	UserID    int64
	Purpose   string
	TokenHash string
	Email     string // address the token was sent to; it is void if the account's email changes
	ExpiresAt time.Time
	CreatedAt time.Time
}

// AccountTokenRepository stores the tokens behind password-reset and
// email-verification links. A user has at most one token per purpose.
type AccountTokenRepository interface {
	// Replace stores a token and discards the user's earlier one for that purpose.
	Replace(token *AccountToken) error
	// GetByHash returns nil when there is no such token.
	GetByHash(purpose, tokenHash string) (*AccountToken, error)
	// GetByUser returns nil when the user has no token for the purpose.
	GetByUser(userID int64, purpose string) (*AccountToken, error)
	// Consume deletes the token and reports whether this call was the one that did.
	Consume(id int64) (bool, error)
	DeleteForUser(userID int64, purpose string) error
}

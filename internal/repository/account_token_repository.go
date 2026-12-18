package repository

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/johnzastrow/actalog/internal/domain"
)

// AccountTokenRepository implements domain.AccountTokenRepository
type AccountTokenRepository struct {
	db *sql.DB
}

// NewAccountTokenRepository creates a new account token repository
func NewAccountTokenRepository(db *sql.DB) *AccountTokenRepository {
	return &AccountTokenRepository{db: db}
}

// Replace stores a token and discards the user's earlier one for that purpose
func (r *AccountTokenRepository) Replace(token *domain.AccountToken) (err error) {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to start transaction: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()

	if _, err = tx.Exec(rebindQuery(`DELETE FROM account_tokens WHERE user_id = ? AND purpose = ?`),
		token.UserID, token.Purpose); err != nil {
		return fmt.Errorf("failed to discard earlier token: %w", err)
	}
	// Times are stored in UTC because the column types carry no time zone.
	if _, err = tx.Exec(rebindQuery(`
		INSERT INTO account_tokens (user_id, purpose, token_hash, email, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`),
		token.UserID, token.Purpose, token.TokenHash, token.Email,
		token.ExpiresAt.UTC(), token.CreatedAt.UTC()); err != nil {
		return fmt.Errorf("failed to store token: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit token: %w", err)
	}
	return nil
}

// GetByHash retrieves a token by purpose and hash
func (r *AccountTokenRepository) GetByHash(purpose, tokenHash string) (*domain.AccountToken, error) {
	return r.get(`purpose = ? AND token_hash = ?`, purpose, tokenHash)
}

// GetByUser retrieves a user's token for a purpose
func (r *AccountTokenRepository) GetByUser(userID int64, purpose string) (*domain.AccountToken, error) {
	return r.get(`user_id = ? AND purpose = ?`, userID, purpose)
}

// get runs a lookup; where is always one of the constant conditions above
func (r *AccountTokenRepository) get(where string, args ...interface{}) (*domain.AccountToken, error) {
	token := &domain.AccountToken{}
	err := r.db.QueryRow(rebindQuery(`
		SELECT id, user_id, purpose, token_hash, email, expires_at, created_at
		FROM account_tokens WHERE `+where), args...).Scan(
		&token.ID, &token.UserID, &token.Purpose, &token.TokenHash,
		&token.Email, &token.ExpiresAt, &token.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get token: %w", err)
	}
	return token, nil
}

// Consume deletes a token and reports whether this call deleted it, so that two
// simultaneous requests cannot both use the same link
func (r *AccountTokenRepository) Consume(id int64) (bool, error) {
	result, err := r.db.Exec(rebindQuery(`DELETE FROM account_tokens WHERE id = ?`), id)
	if err != nil {
		return false, fmt.Errorf("failed to consume token: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to consume token: %w", err)
	}
	return rows == 1, nil
}

// DeleteForUser discards a user's token for a purpose
func (r *AccountTokenRepository) DeleteForUser(userID int64, purpose string) error {
	if _, err := r.db.Exec(rebindQuery(`DELETE FROM account_tokens WHERE user_id = ? AND purpose = ?`), userID, purpose); err != nil {
		return fmt.Errorf("failed to delete token: %w", err)
	}
	return nil
}

package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/johnzastrow/actalog/internal/domain"
)

// memTokenRepo is an in-memory domain.AccountTokenRepository
type memTokenRepo struct {
	tokens     []*domain.AccountToken
	nextID     int64
	replaceErr error
}

func (m *memTokenRepo) Replace(token *domain.AccountToken) error {
	if m.replaceErr != nil {
		return m.replaceErr
	}
	if err := m.DeleteForUser(token.UserID, token.Purpose); err != nil {
		return err
	}
	m.nextID++
	stored := *token
	stored.ID = m.nextID
	m.tokens = append(m.tokens, &stored)
	return nil
}

func (m *memTokenRepo) find(match func(*domain.AccountToken) bool) *domain.AccountToken {
	for _, t := range m.tokens {
		if match(t) {
			return t
		}
	}
	return nil
}

func (m *memTokenRepo) GetByHash(purpose, hash string) (*domain.AccountToken, error) {
	return m.find(func(t *domain.AccountToken) bool { return t.Purpose == purpose && t.TokenHash == hash }), nil
}

func (m *memTokenRepo) GetByUser(userID int64, purpose string) (*domain.AccountToken, error) {
	return m.find(func(t *domain.AccountToken) bool { return t.UserID == userID && t.Purpose == purpose }), nil
}

func (m *memTokenRepo) remove(match func(*domain.AccountToken) bool) bool {
	kept, removed := m.tokens[:0], false
	for _, t := range m.tokens {
		if match(t) {
			removed = true
		} else {
			kept = append(kept, t)
		}
	}
	m.tokens = kept
	return removed
}

func (m *memTokenRepo) Consume(id int64) (bool, error) {
	return m.remove(func(t *domain.AccountToken) bool { return t.ID == id }), nil
}

func (m *memTokenRepo) DeleteForUser(userID int64, purpose string) error {
	m.remove(func(t *domain.AccountToken) bool { return t.UserID == userID && t.Purpose == purpose })
	return nil
}

// linkFixture is a user service with one registered account
func linkFixture(t *testing.T) (*UserService, *domain.User, *memTokenRepo) {
	t.Helper()
	s := newTestUserService(true)
	user, _, err := s.Register("Test User", "test@example.com", "OldPassword123")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return s, user, s.tokens.repo.(*memTokenRepo)
}

func issueFor(t *testing.T, s *UserService, user *domain.User, purpose string) string {
	t.Helper()
	token, err := s.tokens.issue(user, purpose)
	if err != nil {
		t.Fatalf("issue() error = %v", err)
	}
	return token
}

func TestTokensAreStoredHashed(t *testing.T) {
	s, user, repo := linkFixture(t)
	token := issueFor(t, s, user, domain.TokenPurposePasswordReset)
	if len(token) != 64 {
		t.Errorf("token has %d characters, want 64", len(token))
	}
	if repo.tokens[0].TokenHash == token {
		t.Error("the token itself was stored")
	}
}

func TestLinksKeepTheTokenInTheFragment(t *testing.T) {
	for _, url := range []string{passwordResetURL("https://x.test/", "T"), verifyEmailURL("https://x.test", "T")} {
		if !strings.HasPrefix(url, "https://x.test/") || strings.Contains(url, "test//") || !strings.HasSuffix(url, "#token=T") {
			t.Errorf("unexpected link %q", url)
		}
	}
}

func TestResetLinkRefusals(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, s *UserService, user *domain.User, repo *memTokenRepo)
		want   error
	}{
		{"expired", func(_ *testing.T, _ *UserService, _ *domain.User, repo *memTokenRepo) {
			repo.tokens[0].ExpiresAt = time.Now().Add(-time.Minute)
		}, ErrResetTokenExpired},
		{"email changed since", func(t *testing.T, s *UserService, user *domain.User, _ *memTokenRepo) {
			if _, err := s.UpdateProfile(user.ID, "", "new@example.com", nil); err != nil {
				t.Fatal(err)
			}
		}, ErrInvalidResetToken},
		{"account disabled", func(t *testing.T, s *UserService, user *domain.User, _ *memTokenRepo) {
			if err := s.userRepo.DisableAccount(user.ID, 1, "test"); err != nil {
				t.Fatal(err)
			}
		}, ErrInvalidResetToken},
		{"password changed since", func(t *testing.T, s *UserService, user *domain.User, _ *memTokenRepo) {
			if err := s.ChangePassword(user.ID, "OldPassword123", "OtherPassword123"); err != nil {
				t.Fatal(err)
			}
		}, ErrInvalidResetToken},
		{"newer link sent", func(t *testing.T, s *UserService, user *domain.User, _ *memTokenRepo) {
			issueFor(t, s, user, domain.TokenPurposePasswordReset)
		}, ErrInvalidResetToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, user, repo := linkFixture(t)
			token := issueFor(t, s, user, domain.TokenPurposePasswordReset)
			tt.change(t, s, user, repo)
			if err := s.ResetPassword(token, "NewPassword123"); !errors.Is(err, tt.want) {
				t.Errorf("ResetPassword() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLinksWorkForOnePurposeOnly(t *testing.T) {
	s, user, _ := linkFixture(t)
	if err := s.VerifyEmail(issueFor(t, s, user, domain.TokenPurposePasswordReset)); err != ErrInvalidVerificationToken {
		t.Errorf("VerifyEmail() with a reset token: error = %v", err)
	}
	if err := s.ResetPassword(issueFor(t, s, user, domain.TokenPurposeEmailVerification), "NewPassword123"); err != ErrInvalidResetToken {
		t.Errorf("ResetPassword() with a verification token: error = %v", err)
	}
}

func TestWeakPasswordKeepsTheLink(t *testing.T) {
	s, user, _ := linkFixture(t)
	token := issueFor(t, s, user, domain.TokenPurposePasswordReset)
	if err := s.ResetPassword(token, "weak"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("error = %v, want ErrWeakPassword", err)
	}
	if err := s.ResetPassword(token, "NewPassword123"); err != nil {
		t.Errorf("the link no longer works after a weak password: %v", err)
	}
}

func TestResetUnlocksTheAccount(t *testing.T) {
	s, user, _ := linkFixture(t)
	if err := s.userRepo.LockAccount(user.ID, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(issueFor(t, s, user, domain.TokenPurposePasswordReset), "NewPassword123"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(user.Email, "NewPassword123"); err != nil {
		t.Errorf("Login() after reset: %v", err)
	}
}

func TestAnonymousRequestsCannotFloodAnInbox(t *testing.T) {
	s, user, repo := linkFixture(t)
	mail := s.emailService.(*mockEmailService)
	before := len(mail.sentEmails)
	for i := 0; i < 3; i++ {
		if err := s.RequestPasswordReset(user.Email); err != nil {
			t.Fatal(err)
		}
	}
	if sent := len(mail.sentEmails) - before; sent != 1 {
		t.Errorf("%d emails sent within the cooldown, want 1", sent)
	}
	repo.tokens[0].CreatedAt = time.Now().Add(-2 * emailLinkCooldown)
	if err := s.RequestPasswordReset(user.Email); err != nil {
		t.Fatal(err)
	}
	if sent := len(mail.sentEmails) - before; sent != 2 {
		t.Errorf("%d emails sent after the cooldown, want 2", sent)
	}
}

func TestNoLinkForDisabledAccount(t *testing.T) {
	s, user, repo := linkFixture(t)
	if err := s.userRepo.DisableAccount(user.ID, 1, "test"); err != nil {
		t.Fatal(err)
	}
	if err := s.RequestPasswordReset(user.Email); err != nil {
		t.Errorf("the response reveals the account is disabled: %v", err)
	}
	if len(repo.tokens) != 0 {
		t.Error("a reset link was issued for a disabled account")
	}
}

func TestEmailChangeVerifiesTheNewAddress(t *testing.T) {
	s, user, repo := linkFixture(t)
	if _, err := s.UpdateProfile(user.ID, "", "new@example.com", nil); err != nil {
		t.Fatal(err)
	}
	if len(repo.tokens) != 1 || repo.tokens[0].Email != "new@example.com" {
		t.Fatalf("no verification link for the new address: %+v", repo.tokens)
	}
}

func TestMissingTokenStoreIsAnError(t *testing.T) {
	s, user, _ := linkFixture(t)
	s.SetAccountTokenRepository(nil)
	if err := s.ResetPassword("x", "NewPassword123"); err == nil {
		t.Error("ResetPassword() succeeded without a token store")
	}
	if err := s.RequestPasswordReset(user.Email); err != nil {
		t.Errorf("the response reveals the account exists: %v", err)
	}
}

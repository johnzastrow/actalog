package configs

import "testing"

func TestValidateJWTSecret(t *testing.T) {
	rejected := []string{
		"", "   ",
		"change-this-in-production",
		"your-secret-key-change-this",
		"your-very-secure-random-secret-key-here",
		"changeme-in-production",
		"your_jwt_secret_here",
		"your_secure_random_string_here",
	}
	for _, secret := range rejected {
		if err := (&Config{JWT: JWTConfig{SecretKey: secret}}).ValidateJWTSecret(); err == nil {
			t.Errorf("ValidateJWTSecret() accepted %q", secret)
		}
	}
	for _, secret := range []string{"local-test-secret", "test_secret_12345", "3f9a0c5be1d27784"} {
		if err := (&Config{JWT: JWTConfig{SecretKey: secret}}).ValidateJWTSecret(); err != nil {
			t.Errorf("ValidateJWTSecret() rejected %q: %v", secret, err)
		}
	}
}

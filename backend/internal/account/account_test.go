package account_test

import (
	"strings"
	"testing"

	"github.com/Vidal322/activity-library/internal/account"
)

func TestValidateSignup(t *testing.T) {
	tests := []struct {
		name, email, password string
		want                  string
	}{
		{"", "a@example.test", "longenough", "name, email and password are required"},
		{"Ana", "", "longenough", "name, email and password are required"},
		{"Ana", "a@example.test", "", "name, email and password are required"},
		{strings.Repeat("é", 101), "a@example.test", "longenough", "name must not be longer than 100 characters"},
		{"Ana", strings.Repeat("a", 250) + "@b.co", "longenough", "email must not be longer than 254 characters"},
		{"Ana", "a@example.test", "short12", "password must be at least 8 characters"},
		{"Ana", "a@example.test", strings.Repeat("a", 1025), "password must not be longer than 1024 characters"},
		{"Ana", "not-an-email", "longenough", "email is not a valid address"},
		{"Ana", "Ana <ana@example.test>", "longenough", "email is not a valid address"},
		{strings.Repeat("é", 100), "a@example.test", "longenough", ""},
	}

	for _, tt := range tests {
		if got := account.ValidateSignup(tt.name, tt.email, tt.password); got != tt.want {
			t.Errorf("ValidateSignup(%.20q, %.20q, %.10q) = %q, want %q", tt.name, tt.email, tt.password, got, tt.want)
		}
	}
}

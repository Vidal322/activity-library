package account

import (
	"fmt"
	"net/mail"
	"unicode/utf8"
)

const (
	MaxName     = 100
	MaxEmail    = 254
	MinPassword = 8
	MaxPassword = 1024
)

func ValidateSignup(name, email, password string) string {
	switch {
	case name == "", email == "", password == "":
		return "name, email and password are required"

	case utf8.RuneCountInString(name) > MaxName:
		return fmt.Sprintf("name must not be longer than %d characters", MaxName)

	case len(email) > MaxEmail:
		return fmt.Sprintf("email must not be longer than %d characters", MaxEmail)

	case utf8.RuneCountInString(password) < MinPassword:
		return fmt.Sprintf("password must be at least %d characters", MinPassword)

	case len(password) > MaxPassword:
		return fmt.Sprintf("password must not be longer than %d characters", MaxPassword)
	}

	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "email is not a valid address"
	}

	return ""
}

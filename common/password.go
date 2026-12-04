package common

import (
	"errors"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	PasswordMinLength = 8
	PasswordMaxLength = 72 // bcrypt only uses the first 72 bytes
)

var ErrPasswordLength = errors.New("密码长度需为 8 到 72 个字符")

// ValidatePassword checks the length rules shared by login setup, account creation and password change.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < PasswordMinLength || len(password) > PasswordMaxLength {
		return ErrPasswordLength
	}
	return nil
}

func Password2Hash(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hashed), err
}

func ValidatePasswordAndHash(password string, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

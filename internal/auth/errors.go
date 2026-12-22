package auth

import "errors"

var (
	ErrNoUserID = errors.New("user ID missing from context")
)

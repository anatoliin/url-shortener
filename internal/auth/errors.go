package auth

type unauthorizedError struct{}

func (unauthorizedError) Error() string { return "unauthorized user identity" }

type NoUserIDError struct{}

func (NoUserIDError) Error() string { return "user ID missing from context" }
func (NoUserIDError) Is(target error) bool {
	_, ok := target.(unauthorizedError)
	return ok
}

var (
	ErrNoUserID     error = NoUserIDError{}
	ErrUnauthorized error = unauthorizedError{}
)

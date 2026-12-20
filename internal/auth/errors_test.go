package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUserIDDistinguishesMissingIdentity(t *testing.T) {
	userID, err := UserID(context.Background())

	require.Empty(t, userID)
	require.ErrorIs(t, err, ErrNoUserID)
	require.ErrorIs(t, err, ErrUnauthorized)
	var missingUserIDErr NoUserIDError
	require.ErrorAs(t, err, &missingUserIDErr)
}

package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestJWTMiddlewareIssuesAndReusesCookie(t *testing.T) {
	middleware, err := NewJWTMiddleware([]byte("0123456789abcdef0123456789abcdef"))
	require.NoError(t, err)

	var firstUserID, secondUserID string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, _ := UserID(r.Context())
		if firstUserID == "" {
			firstUserID = userID
		} else {
			secondUserID = userID
		}
		w.WriteHeader(http.StatusNoContent)
	})
	handler := middleware.Handler(next)

	firstResponse := httptest.NewRecorder()
	handler.ServeHTTP(firstResponse, httptest.NewRequest(http.MethodGet, "/", nil))

	cookies := firstResponse.Result().Cookies()
	require.Len(t, cookies, 1)
	cookie := cookies[0]
	require.Equal(t, CookieName, cookie.Name)
	require.True(t, cookie.HttpOnly)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	require.NotEmpty(t, firstUserID)

	token, err := jwt.ParseWithClaims(cookie.Value, &claims{}, func(token *jwt.Token) (any, error) {
		return []byte("0123456789abcdef0123456789abcdef"), nil
	})
	require.NoError(t, err)
	require.True(t, token.Valid)
	require.Equal(t, firstUserID, token.Claims.(*claims).UserID)

	secondRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	secondRequest.AddCookie(cookie)
	secondResponse := httptest.NewRecorder()
	handler.ServeHTTP(secondResponse, secondRequest)

	require.Equal(t, firstUserID, secondUserID)
	require.Empty(t, secondResponse.Result().Cookies())
}

func TestJWTMiddlewareReplacesInvalidCookie(t *testing.T) {
	middleware, err := NewJWTMiddleware([]byte("0123456789abcdef0123456789abcdef"))
	require.NoError(t, err)
	handler := middleware.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: CookieName, Value: "invalid"})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	require.Len(t, response.Result().Cookies(), 1)
	require.NotEmpty(t, response.Result().Cookies()[0].Value)
}

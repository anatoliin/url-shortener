package router_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/anatoliin/url-shortener/internal/auth"
	"github.com/anatoliin/url-shortener/internal/repository"
	"github.com/anatoliin/url-shortener/internal/router"
	"github.com/golang-jwt/jwt/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestGetUserURLsReturnsOnlyCurrentUsersURLs(t *testing.T) {
	redirectURL, err := url.Parse("https://short.example/base")
	require.NoError(t, err)
	repo := repository.NewURLMemoryRepository(make(map[string]string))
	handler, err := router.NewRouter(redirectURL, repo, zerolog.Nop(), []byte("0123456789abcdef0123456789abcdef"))
	require.NoError(t, err)

	shortenRequest := httptest.NewRequest(http.MethodPost, "/api/shorten", bytes.NewBufferString(`{"url":"https://original.example/path"}`))
	shortenResponse := httptest.NewRecorder()
	handler.ServeHTTP(shortenResponse, shortenRequest)
	require.Equal(t, http.StatusCreated, shortenResponse.Code)
	cookies := shortenResponse.Result().Cookies()
	require.Len(t, cookies, 1)

	var shortened struct {
		Result string `json:"result"`
	}
	require.NoError(t, json.Unmarshal(shortenResponse.Body.Bytes(), &shortened))

	listRequest := httptest.NewRequest(http.MethodGet, "/api/user/urls", nil)
	listRequest.AddCookie(cookies[0])
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, listRequest)
	require.Equal(t, http.StatusOK, listResponse.Code)

	var urls []struct {
		ShortURL    string `json:"short_url"`
		OriginalURL string `json:"original_url"`
	}
	require.NoError(t, json.Unmarshal(listResponse.Body.Bytes(), &urls))
	require.Len(t, urls, 1)
	require.Equal(t, shortened.Result, urls[0].ShortURL)
	require.Equal(t, "https://original.example/path", urls[0].OriginalURL)
	require.Equal(t, "application/json", listResponse.Header().Get("Content-Type"))

	otherUserResponse := httptest.NewRecorder()
	handler.ServeHTTP(otherUserResponse, httptest.NewRequest(http.MethodGet, "/api/user/urls", nil))
	require.Equal(t, http.StatusNoContent, otherUserResponse.Code)
	require.Empty(t, otherUserResponse.Body.String())
}

func TestGetUserURLsRejectsCookieWithoutUserID(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	redirectURL, err := url.Parse("https://short.example")
	require.NoError(t, err)
	repo := repository.NewURLMemoryRepository(make(map[string]string))
	handler, err := router.NewRouter(redirectURL, repo, zerolog.Nop(), []byte(secret))
	require.NoError(t, err)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	})
	tokenString, err := token.SignedString([]byte(secret))
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodGet, "/api/user/urls", nil)
	request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: tokenString})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	require.Equal(t, http.StatusUnauthorized, response.Code)
}

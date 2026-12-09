package auth

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const CookieName = "jwt"

const tokenLifetime = 30 * 24 * time.Hour

type claims struct {
	UserID string `json:"userId"`
	jwt.RegisteredClaims
}

type userIDContextKey struct{}
type invalidUserIDCookieContextKey struct{}

type JWTMiddleware struct {
	secret []byte
}

func NewJWTMiddleware(secret []byte) (*JWTMiddleware, error) {
	if len(secret) < 32 {
		return nil, fmt.Errorf("JWT secret must be at least 32 bytes")
	}
	return &JWTMiddleware{secret: append([]byte(nil), secret...)}, nil
}

func UserID(ctx context.Context) (string, bool) {
	userID, ok := ctx.Value(userIDContextKey{}).(string)
	return userID, ok
}

func HasInvalidUserIDCookie(ctx context.Context) bool {
	invalid, _ := ctx.Value(invalidUserIDCookieContextKey{}).(bool)
	return invalid
}

func (m *JWTMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, cookieErr := r.Cookie(CookieName)
		userID := ""
		invalidUserIDCookie := false
		if cookieErr == nil {
			userID = m.userIDFromToken(cookie.Value)
			invalidUserIDCookie = userID == ""
		}

		if userID == "" {
			var err error
			userID, err = newUserID()
			if err != nil {
				http.Error(w, "failed to create user identity", http.StatusInternalServerError)
				return
			}
			token, err := m.createToken(userID)
			if err != nil {
				http.Error(w, "failed to create user identity", http.StatusInternalServerError)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name:     CookieName,
				Value:    token,
				Path:     "/",
				Expires:  time.Now().Add(tokenLifetime),
				MaxAge:   int(tokenLifetime.Seconds()),
				HttpOnly: true,
				Secure:   r.TLS != nil,
				SameSite: http.SameSiteLaxMode,
			})
		}

		ctx := context.WithValue(r.Context(), userIDContextKey{}, userID)
		ctx = context.WithValue(ctx, invalidUserIDCookieContextKey{}, invalidUserIDCookie)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *JWTMiddleware) userIDFromToken(tokenString string) string {
	token, err := jwt.ParseWithClaims(tokenString, &claims{}, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return m.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid {
		return ""
	}
	tokenClaims, ok := token.Claims.(*claims)
	if !ok {
		return ""
	}
	return tokenClaims.UserID
}

func (m *JWTMiddleware) createToken(userID string) (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenLifetime)),
		},
	})
	return token.SignedString(m.secret)
}

func newUserID() (string, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}

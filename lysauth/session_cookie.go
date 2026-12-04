package lysauth

import (
	"fmt"
	"net/http"
)

// SessionCookieName is the name of the cookie that carries the session token.
const SessionCookieName string = "__Host-lys_session"

// SetSessionCookie sets a secure, host-only session cookie.
func SetSessionCookie(w http.ResponseWriter, token string) error {
	if token == "" {
		return fmt.Errorf("session token is empty")
	}
	cookie := &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
	if err := cookie.Valid(); err != nil {
		return fmt.Errorf("invalid session cookie: %w", err)
	}
	http.SetCookie(w, cookie)
	return nil
}

// ClearSessionCookie expires the session cookie.
func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

package lysauth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSessionCookieHelpers(t *testing.T) {
	recorder := httptest.NewRecorder()
	if err := SetSessionCookie(recorder, "session-token"); err != nil {
		t.Fatalf("SetSessionCookie returned unexpected error: %v", err)
	}

	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("SetSessionCookie cookie count = %d, want 1", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != SessionCookieName || cookie.Value != "session-token" {
		t.Fatalf("SetSessionCookie cookie = %q:%q, want %q:%q", cookie.Name, cookie.Value, SessionCookieName, "session-token")
	}
	if cookie.Path != "/" || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("SetSessionCookie security attributes mismatch: %+v", cookie)
	}

	recorder = httptest.NewRecorder()
	ClearSessionCookie(recorder)
	cookies = recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("ClearSessionCookie cookie count = %d, want 1", len(cookies))
	}
	cookie = cookies[0]
	if cookie.Name != SessionCookieName || cookie.Path != "/" || cookie.MaxAge != -1 ||
		!cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("ClearSessionCookie attributes mismatch: %+v", cookie)
	}

	recorder = httptest.NewRecorder()
	if err := SetSessionCookie(recorder, ""); err == nil {
		t.Fatal("SetSessionCookie with empty token expected error, got nil")
	}
}

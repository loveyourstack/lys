package lysauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/loveyourstack/lys/lyserr"
)

func TestGenerateSessionToken(t *testing.T) {
	first, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken returned unexpected error: %v", err)
	}
	second, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken returned unexpected error: %v", err)
	}
	for _, token := range []string{first, second} {
		decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
		if err != nil || len(token) != 43 || len(decoded) != 32 {
			t.Fatalf("invalid session token format: %q", token)
		}
	}
	if first == second {
		t.Fatal("GenerateSessionToken returned the same token twice")
	}
}

func TestGenerateSessionTokenRandomError(t *testing.T) {
	original := rand.Reader
	rand.Reader = errorReader{}
	t.Cleanup(func() { rand.Reader = original })

	token, err := GenerateSessionToken()
	if token != "" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("GenerateSessionToken = %q, %v; want empty token and random source error", token, err)
	}
}

func TestGenerateSessionTokenEncodesRandomBytes(t *testing.T) {
	random := bytes.Repeat([]byte{0xfb, 0xff}, 16)
	original := rand.Reader
	rand.Reader = bytes.NewReader(random)
	t.Cleanup(func() { rand.Reader = original })

	token, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken returned unexpected error: %v", err)
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || !bytes.Equal(decoded, random) || !strings.ContainsAny(token, "-") || !strings.ContainsAny(token, "_") {
		t.Fatalf("GenerateSessionToken did not encode the supplied bytes as base64url: %q, %v", token, err)
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestClientIpFromCtx(t *testing.T) {
	tests := []struct {
		name    string
		ctx     context.Context
		wantIP  netip.Addr
		wantErr bool
	}{
		{
			name:   "client IP is set",
			ctx:    WithClientIp(context.Background(), netip.MustParseAddr("203.0.113.1")),
			wantIP: netip.MustParseAddr("203.0.113.1"),
		},
		{
			name:    "client IP is missing",
			ctx:     context.Background(),
			wantErr: true,
		},
		{
			name:    "client IP is invalid",
			ctx:     WithClientIp(context.Background(), netip.Addr{}),
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIP, err := ClientIpFromCtx(tc.ctx)
			if tc.wantErr {
				if err == nil {
					t.Fatal("ClientIpFromCtx expected an error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("ClientIpFromCtx returned unexpected error: %v", err)
			}
			if gotIP != tc.wantIP {
				t.Fatalf("ClientIpFromCtx IP mismatch: got %q, want %q", gotIP, tc.wantIP)
			}
		})
	}
}

func TestGetBearerToken(t *testing.T) {
	tests := []struct {
		name      string
		headers   http.Header
		wantToken string
		wantErr   string
		wantUser  bool
	}{
		{
			name: "valid bearer token",
			headers: http.Header{
				"Authorization": []string{"Bearer abc123"},
			},
			wantToken: "abc123",
		},
		{
			name:     "missing authorization header",
			headers:  http.Header{},
			wantErr:  "Header missing or empty",
			wantUser: true,
		},
		{
			name: "authorization header has no values",
			headers: http.Header{
				"Authorization": []string{},
			},
			wantErr:  "Header missing or empty",
			wantUser: true,
		},
		{
			name: "authorization header value empty",
			headers: http.Header{
				"Authorization": []string{""},
			},
			wantErr:  "Header missing or empty",
			wantUser: true,
		},
		{
			name: "authorization header wrong prefix",
			headers: http.Header{
				"Authorization": []string{"Token abc123"},
			},
			wantErr:  "Header value must start with 'Bearer '",
			wantUser: true,
		},
		{
			name: "authorization header too short",
			headers: http.Header{
				"Authorization": []string{"Bearer "},
			},
			wantErr:  "Header value too short - must be at least 8 characters",
			wantUser: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotToken, err := GetBearerToken(tc.headers.Get("Authorization"))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("GetBearerToken returned unexpected error: %v", err)
				}
				if gotToken != tc.wantToken {
					t.Fatalf("GetBearerToken token mismatch: got %q, want %q", gotToken, tc.wantToken)
				}
				return
			}

			if err == nil {
				t.Fatalf("GetBearerToken expected error %q, got nil", tc.wantErr)
			}
			if err.Error() != tc.wantErr {
				t.Fatalf("GetBearerToken error mismatch: got %q, want %q", err.Error(), tc.wantErr)
			}

			if tc.wantUser {
				if _, ok := errors.AsType[lyserr.User](err); !ok {
					t.Fatalf("expected lyserr.User, got %T", err)
				}
			}
		})
	}
}

func TestGetIpAddr(t *testing.T) {
	tests := []struct {
		name            string
		remoteAddr      string
		xRealIpHeader   string
		useRealIpHeader bool
		wantIP          netip.Addr
		wantErr         string
	}{
		{
			name:       "remote addr success without real ip header",
			remoteAddr: "10.2.3.4:8080",
			wantIP:     netip.MustParseAddr("10.2.3.4"),
		},
		{
			name:       "remote ipv6 success without real ip header",
			remoteAddr: "[2001:db8::11]:8080",
			wantIP:     netip.MustParseAddr("2001:db8::11"),
		},
		{
			name:       "remote ipv4-mapped ipv6 is normalized",
			remoteAddr: "[::ffff:198.51.100.42]:8080",
			wantIP:     netip.MustParseAddr("198.51.100.42"),
		},
		{
			name:       "remote addr missing port",
			remoteAddr: "10.2.3.4",
			wantErr:    "net.SplitHostPort failed",
		},
		{
			name:       "remote addr invalid ip",
			remoteAddr: "not-an-ip:8080",
			wantErr:    "invalid RemoteAddr IP: not-an-ip",
		},
		{
			name:            "real ip header requires loopback proxy",
			remoteAddr:      "10.2.3.4:8080",
			xRealIpHeader:   "203.0.113.8",
			useRealIpHeader: true,
			wantErr:         "remote IP 10.2.3.4 is not loopback, but useRealIpHeader is true",
		},
		{
			name:            "real ip header missing",
			remoteAddr:      "127.0.0.1:8080",
			useRealIpHeader: true,
			wantErr:         "X-Real-IP header is empty",
		},
		{
			name:            "real ip header invalid",
			remoteAddr:      "127.0.0.1:8080",
			xRealIpHeader:   "bad-ip",
			useRealIpHeader: true,
			wantErr:         "invalid X-Real-IP: bad-ip",
		},
		{
			name:            "real ip header is trimmed",
			remoteAddr:      "127.0.0.1:8080",
			xRealIpHeader:   " 203.0.113.7 ",
			useRealIpHeader: true,
			wantIP:          netip.MustParseAddr("203.0.113.7"),
		},
		{
			name:            "real ip header ipv6",
			remoteAddr:      "[::1]:8080",
			xRealIpHeader:   "2001:db8::20",
			useRealIpHeader: true,
			wantIP:          netip.MustParseAddr("2001:db8::20"),
		},
		{
			name:            "real ip header mapped ipv4 is normalized",
			remoteAddr:      "127.0.0.1:8080",
			xRealIpHeader:   "::ffff:198.51.100.44",
			useRealIpHeader: true,
			wantIP:          netip.MustParseAddr("198.51.100.44"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIP, err := GetIpAddr(tc.remoteAddr, tc.xRealIpHeader, tc.useRealIpHeader)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("GetIpAddr returned unexpected error: %v", err)
				}
				if gotIP != tc.wantIP {
					t.Fatalf("GetIpAddr IP mismatch: got %q, want %q", gotIP, tc.wantIP)
				}
				return
			}

			if err == nil {
				t.Fatalf("GetIpAddr expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("GetIpAddr error mismatch: got %q, want contains %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestGetIpAddrFromReq(t *testing.T) {
	tests := []struct {
		name            string
		remoteAddr      string
		xRealIpHeader   string
		useRealIpHeader bool
		wantIP          netip.Addr
	}{
		{
			name:          "uses remote addr when real ip header disabled",
			remoteAddr:    "198.51.100.1:8080",
			xRealIpHeader: "203.0.113.1",
			wantIP:        netip.MustParseAddr("198.51.100.1"),
		},
		{
			name:            "uses real ip header when enabled",
			remoteAddr:      "127.0.0.1:8080",
			xRealIpHeader:   "203.0.113.1",
			useRealIpHeader: true,
			wantIP:          netip.MustParseAddr("203.0.113.1"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
			if err != nil {
				t.Fatalf("failed creating request: %v", err)
			}
			req.RemoteAddr = tc.remoteAddr
			req.Header.Set("X-Real-IP", tc.xRealIpHeader)

			gotIP, err := GetIpAddrFromReq(req, tc.useRealIpHeader)
			if err != nil {
				t.Fatalf("GetIpAddrFromReq returned unexpected error: %v", err)
			}
			if gotIP != tc.wantIP {
				t.Fatalf("GetIpAddrFromReq IP mismatch: got %q, want %q", gotIP, tc.wantIP)
			}
		})
	}
}

func TestIsWebSocket(t *testing.T) {
	tests := []struct {
		name    string
		headers http.Header
		want    bool
	}{
		{
			name: "upgrade websocket",
			headers: http.Header{
				"Upgrade": []string{"websocket"},
			},
			want: true,
		},
		{
			name:    "no upgrade header",
			headers: http.Header{},
			want:    false,
		},
		{
			name: "upgrade header no values",
			headers: http.Header{
				"Upgrade": []string{},
			},
			want: false,
		},
		{
			name: "upgrade value case insensitive",
			headers: http.Header{
				"Upgrade": []string{"WebSocket"},
			},
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := IsWebSocket(tc.headers)
			if got != tc.want {
				t.Fatalf("IsWebSocket mismatch: got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGetSessionCookieToken(t *testing.T) {
	tests := []struct {
		name      string
		cookie    string
		wantToken string
		wantErr   string
	}{
		{
			name:      "session cookie present",
			cookie:    "other=ignored; session=abc123",
			wantToken: "abc123",
		},
		{
			name:    "session cookie missing",
			cookie:  "other=abc123",
			wantErr: "session cookie is missing",
		},
		{
			name:    "session cookie empty",
			cookie:  "session=",
			wantErr: "session cookie is empty or duplicated",
		},
		{
			name:    "session cookie duplicated",
			cookie:  "session=first; session=second",
			wantErr: "session cookie is empty or duplicated",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
			if err != nil {
				t.Fatalf("failed creating request: %v", err)
			}
			req.Header.Set("Cookie", tc.cookie)

			gotToken, err := getSessionCookieToken(req, "session")
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("getSessionCookieToken returned unexpected error: %v", err)
				}
				if gotToken != tc.wantToken {
					t.Fatalf("getSessionCookieToken token mismatch: got %q, want %q", gotToken, tc.wantToken)
				}
				return
			}

			if gotToken != "" {
				t.Fatalf("getSessionCookieToken returned token %q with an error", gotToken)
			}
			userErr, ok := errors.AsType[lyserr.User](err)
			if !ok {
				t.Fatalf("expected lyserr.User, got %T", err)
			}
			if userErr.Message != tc.wantErr || userErr.StatusCode != http.StatusForbidden {
				t.Fatalf("getSessionCookieToken error = %#v; want message %q and status %d",
					userErr, tc.wantErr, http.StatusForbidden)
			}
		})
	}
}

func TestNormalizeOrigin(t *testing.T) {
	tests := []struct {
		name    string
		origin  string
		want    string
		wantErr bool
	}{
		{
			name:   "lowercases scheme and host",
			origin: "HTTPS://Example.COM",
			want:   "https://example.com",
		},
		{
			name:   "removes default http port",
			origin: "http://example.com:80",
			want:   "http://example.com",
		},
		{
			name:   "removes default https port",
			origin: "https://example.com:443",
			want:   "https://example.com",
		},
		{
			name:   "preserves non-default port",
			origin: "https://Example.COM:8443",
			want:   "https://example.com:8443",
		},
		{
			name:   "preserves ipv6 host",
			origin: "http://[2001:DB8::1]:8080",
			want:   "http://[2001:db8::1]:8080",
		},
		{
			name:    "malformed url",
			origin:  "://",
			wantErr: true,
		},
		{
			name:    "unsupported scheme",
			origin:  "ftp://example.com",
			wantErr: true,
		},
		{
			name:    "missing host",
			origin:  "https:///path",
			wantErr: true,
		},
		{
			name:    "userinfo is rejected",
			origin:  "https://user@example.com",
			wantErr: true,
		},
		{
			name:    "path is rejected",
			origin:  "https://example.com/path",
			wantErr: true,
		},
		{
			name:    "query is rejected",
			origin:  "https://example.com?",
			wantErr: true,
		},
		{
			name:    "fragment is rejected",
			origin:  "https://example.com#fragment",
			wantErr: true,
		},
		{
			name:    "opaque url is rejected",
			origin:  "https:example.com",
			wantErr: true,
		},
		{
			name:    "empty port is rejected",
			origin:  "https://example.com:",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeOrigin(tc.origin)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("normalizeOrigin(%q) expected an error, got %q", tc.origin, got)
				}
				if got != "" {
					t.Fatalf("normalizeOrigin(%q) returned %q with an error", tc.origin, got)
				}
				return
			}

			if err != nil {
				t.Fatalf("normalizeOrigin(%q) returned unexpected error: %v", tc.origin, err)
			}
			if got != tc.want {
				t.Fatalf("normalizeOrigin(%q) = %q, want %q", tc.origin, got, tc.want)
			}
		})
	}
}

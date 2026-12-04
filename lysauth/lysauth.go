package lysauth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/loveyourstack/lys/lyserr"
)

type clientIpCtxKey struct{}

// WithClientIp stores the client's IP address in context.
func WithClientIp(ctx context.Context, ip netip.Addr) context.Context {
	return context.WithValue(ctx, clientIpCtxKey{}, ip)
}

// ClientIpFromCtx retrieves the client's IP address from context if WithClientIp was used to set it.
func ClientIpFromCtx(ctx context.Context) (netip.Addr, error) {
	ip, ok := ctx.Value(clientIpCtxKey{}).(netip.Addr)
	if !ok || !ip.IsValid() {
		return netip.Addr{}, fmt.Errorf("client IP missing or invalid in context")
	}
	return ip, nil
}

// TrustedUIOrigin is a validated origin allowed to authenticate session requests.
// Its zero value is invalid; use NewTrustedUIOrigin to create one.
type TrustedUIOrigin struct {
	origin string
}

// NewTrustedUIOrigin validates and normalizes a trusted UI origin.
func NewTrustedUIOrigin(origin string) (TrustedUIOrigin, error) {
	normalized, err := normalizeOrigin(origin)
	if err != nil {
		return TrustedUIOrigin{}, fmt.Errorf("invalid trusted UI origin: %w", err)
	}
	return TrustedUIOrigin{origin: normalized}, nil
}

// String returns the normalized origin.
func (origin TrustedUIOrigin) String() string {
	return origin.origin
}

// GenerateSessionToken returns a URL-safe, unpadded base64 token with 256 bits of randomness.
func GenerateSessionToken() (string, error) {
	var random [32]byte
	if _, err := io.ReadFull(rand.Reader, random[:]); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(random[:]), nil
}

// GetBearerToken returns the bearer token from the provided header string. For HTTP, pass the value of the "Authorization" header.
func GetBearerToken(headerStr string) (token string, err error) {

	if headerStr == "" {
		return "", lyserr.User{Message: "Header missing or empty", StatusCode: http.StatusForbidden}
	}

	expectedPrefix := "Bearer "
	if !strings.HasPrefix(headerStr, expectedPrefix) {
		return "", lyserr.User{Message: fmt.Sprintf("Header value must start with '%s'", expectedPrefix), StatusCode: http.StatusForbidden}
	}

	expectedLen := len(expectedPrefix) + 1 // at least 1 character for token
	if len(headerStr) < expectedLen {
		return "", lyserr.User{Message: fmt.Sprintf("Header value too short - must be at least %d characters", expectedLen), StatusCode: http.StatusForbidden}
	}

	token = headerStr[len(expectedPrefix):]

	return token, nil
}

// GetIpAddrFromReq is an HTTP request wrapper for GetIpAddr.
func GetIpAddrFromReq(r *http.Request, useRealIpHeader bool) (remoteHostIP netip.Addr, err error) {
	return GetIpAddr(r.RemoteAddr, r.Header.Get("X-Real-IP"), useRealIpHeader)
}

// GetIpAddr returns the remote IP from either remoteAddr or xRealIpHeader.
// useRealIpHeader: set to true when using nginx reverse proxy: actual client IP will be in the X-Real-IP header instead of RemoteAddr.
func GetIpAddr(remoteAddr, xRealIpHeader string, useRealIpHeader bool) (remoteHostIP netip.Addr, err error) {

	// get host ip from RemoteAddr
	ipStr, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("net.SplitHostPort failed: %w", err)
	}

	// parse IP
	remoteHostIP, err = netip.ParseAddr(ipStr)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("invalid RemoteAddr IP: %s", ipStr)
	}

	// if using X-Real-IP, get host ip from that header instead
	if useRealIpHeader {

		// in lys projects, a reverse proxy is used in production, so RemoteAddr should be a loopback IP
		if !remoteHostIP.IsLoopback() {
			return netip.Addr{}, fmt.Errorf("remote IP %s is not loopback, but useRealIpHeader is true", remoteHostIP)
		}

		xRealIpHeader = strings.TrimSpace(xRealIpHeader)
		if xRealIpHeader == "" {
			return netip.Addr{}, fmt.Errorf("X-Real-IP header is empty")
		}

		remoteHostIP, err = netip.ParseAddr(xRealIpHeader)
		if err != nil {
			return netip.Addr{}, fmt.Errorf("invalid X-Real-IP: %s", xRealIpHeader)
		}
	}

	// normalize IPv4-mapped IPv6 to match the canonical form stored in auth structs
	if remoteHostIP.Is4In6() {
		remoteHostIP = remoteHostIP.Unmap()
	}

	if !remoteHostIP.IsValid() {
		return netip.Addr{}, fmt.Errorf("empty remote IP")
	}

	return remoteHostIP, nil
}

// getSessionCookieToken retrieves the session token from the request's cookies, ensuring it is present and not duplicated.
func getSessionCookieToken(r *http.Request, sessionCookieName string) (string, error) {
	var token string
	found := false
	for _, cookie := range r.Cookies() {
		if cookie.Name != sessionCookieName {
			continue
		}
		if found || cookie.Value == "" {
			return "", lyserr.User{Message: "session cookie is empty or duplicated", StatusCode: http.StatusForbidden}
		}
		token = cookie.Value
		found = true
	}
	if !found {
		return "", lyserr.User{Message: "session cookie is missing", StatusCode: http.StatusForbidden}
	}
	return token, nil
}

// IsWebSocket returns true if the request Upgrade header contains "websocket".
func IsWebSocket(header http.Header) bool {

	upgradeHeaderVal := header.Get("Upgrade")
	if strings.EqualFold(upgradeHeaderVal, "websocket") {
		return true
	}

	return false
}

// normalizeOrigin validates an origin URL and returns a lowercase scheme and host.
func normalizeOrigin(origin string) (string, error) {

	parsed, err := url.Parse(origin)
	if err != nil {
		return "", fmt.Errorf("parse origin: %w", err)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if parsed.Opaque != "" || parsed.User != nil || parsed.Hostname() == "" ||
		parsed.Path != "" || parsed.RawQuery != "" || parsed.ForceQuery ||
		parsed.Fragment != "" || parsed.RawFragment != "" {
		return "", fmt.Errorf("origin must contain only a scheme and host")
	}
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("origin scheme must be http or https")
	}
	if strings.HasSuffix(parsed.Host, ":") {
		return "", fmt.Errorf("origin has an empty port")
	}

	host := strings.ToLower(parsed.Host)
	defaultPort := "80"
	if scheme == "https" {
		defaultPort = "443"
	}

	if port := parsed.Port(); port != "" && port == defaultPort {
		host = strings.TrimSuffix(host, ":"+port)
	}
	return scheme + "://" + host, nil
}

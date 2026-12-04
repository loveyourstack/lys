# lysauth

Structs and functions for authentication topics. Work in progress.

## Session cookies

`AppSessions.FromRequest` reads the session token only from the `__Host-lys_session`
cookie for HTTP requests and WebSocket handshakes. It passes the token to
`AppSessions.FromToken` for validation. Bearer authorization headers and WebSocket
`token` query parameters are not accepted.

Use `SetSessionCookie` after creating a session and `ClearSessionCookie` when
logging out. The cookie is `Secure`, `HttpOnly`, `SameSite=Strict`, scoped to `/`,
and has no `Domain` attribute. The `__Host-` prefix requires HTTPS and these
host-only attributes in browsers.

Pass the trusted UI origin to `NewAppSessions` when creating the session manager.
It must be an origin only (scheme, host, and optional port), without a path or
trailing slash. The origin is checked on every authenticated HTTP request,
including GET, and every WebSocket handshake. Missing or different origins are
rejected. For example:

```go
sessions, err := lysauth.NewAppSessions(validate, sessionDuration, useRealIPHeader,
	"https://ref.loveyourstack.dev")
```

Use `https://ref.loveyourstack.dev` in production and `http://localhost:3000`
in development. Configure the WebSocket hub with the same trusted UI origin.

Origin validation does not configure CORS. The API must separately allow the
exact UI origin with credentials enabled, and the UI must send requests with
credentials. Handle CORS preflight requests before session authentication.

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

Unsafe HTTP methods require a same-host `Origin`; WebSocket handshakes also
require a same-host `Origin`. The notification hub additionally checks its exact
configured allowed origin during upgrade. `SameSite=Strict` and Origin checks
mitigate CSRF; applications should still ensure state-changing routes use
appropriate authorization.

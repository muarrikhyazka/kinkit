package main

import (
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"time"
	"unicode"
)

const (
	maxJSONBytes      = 1 << 20
	maxMultipartBytes = 10 << 20 // upload handlers apply their own tighter caps
)

// contentSecurityPolicy allows jsdelivr + tessdata for the on-device receipt OCR (react/src/receiptOcr.js).
const contentSecurityPolicy = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval' blob: https://cdn.jsdelivr.net; " +
	"style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; " +
	"connect-src 'self' data: blob: https://cdn.jsdelivr.net https://tessdata.projectnaptha.com; " +
	"worker-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'"

// withGoogle adds what Google Identity Services needs, only when it is turned on.
func withGoogle(csp string) string {
	const g = " https://accounts.google.com/gsi/"
	return strings.NewReplacer(
		"script-src 'self'", "script-src 'self'"+g+"client",
		"style-src 'self'", "style-src 'self'"+g+"style",
		"connect-src 'self'", "connect-src 'self'"+g,
	).Replace(csp) + "; frame-src" + g
}

func securityHeaders(hsts bool) func(http.Handler) http.Handler {
	csp := contentSecurityPolicy
	if googleClientID() != "" {
		csp = withGoogle(csp)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", csp)
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "SAMEORIGIN")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=31536000")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			limit := int64(maxJSONBytes)
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
				limit = maxMultipartBytes
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

// csrfGuard rejects browser writes coming from another origin. SameSite=Lax
// alone still lets sibling subdomains through; non-browser clients (phone app,
// bots) don't send Sec-Fetch-Site.
func csrfGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			site := r.Header.Get("Sec-Fetch-Site")
			if (site == "cross-site" || site == "same-site") &&
				!strings.HasPrefix(r.URL.Path, "/api/bot/") && !strings.HasPrefix(r.URL.Path, "/api/internal/") {
				jsonError(w, http.StatusForbidden, "cross-site request blocked")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// redactQueryForLog keeps TV (?k=) and verify/reset (?token=) secrets out of
// the access log, which reads RequestURI; handlers read r.URL.
func redactQueryForLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Has("k") || q.Has("token") {
			r.RequestURI = r.URL.Path + "?redacted"
		}
		next.ServeHTTP(w, r)
	})
}

// validEmail is deliberately loose; it mainly keeps control characters out of logs and mail headers.
func validEmail(email string) bool {
	at := strings.IndexByte(email, '@')
	return at > 0 && at < len(email)-1 && len(email) <= 254 &&
		strings.IndexFunc(email, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) < 0
}

// passwordProblem: bcrypt refuses more than 72 bytes.
func passwordProblem(p string) string {
	switch {
	case len(p) < 8:
		return "password must be 8+ characters"
	case len(p) > 72:
		return "password must be at most 72 characters"
	}
	return ""
}

// allowPrivateHomeservers lets self-hosters point Matrix at a LAN server.
var allowPrivateHomeservers = parseBoolDefault(os.Getenv("ALLOW_PRIVATE_HOMESERVERS"), false)

func publicIP(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a)
}

// matrixHTTPClient talks to a user-supplied homeserver URL, so it refuses to
// connect to internal addresses (checked after DNS resolution).
var matrixHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{DialContext: (&net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			if allowPrivateHomeservers {
				return nil
			}
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !publicIP(ap.Addr()) {
				log.Printf("matrix: blocked non-public homeserver address %s", address)
				return &net.AddrError{Err: "homeserver address is not public", Addr: address}
			}
			return nil
		},
	}).DialContext},
}

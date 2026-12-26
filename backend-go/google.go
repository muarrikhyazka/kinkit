package main

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Google sign-in: clients obtain an ID token from Google Identity Services and
// post it here. Off unless GOOGLE_CLIENT_ID is set.

func googleClientID() string { return strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")) }

const googleCertsURL = "https://www.googleapis.com/oauth2/v3/certs"

var (
	googleKeysMu      sync.Mutex
	googleKeys        map[string]*rsa.PublicKey
	googleKeysFetched time.Time
)

// googleKeyFn is overridden by tests.
var googleKeyFn = fetchGoogleKey

func fetchGoogleKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	googleKeysMu.Lock()
	defer googleKeysMu.Unlock()
	age := time.Since(googleKeysFetched)
	if k, ok := googleKeys[kid]; ok && age < 6*time.Hour {
		return k, nil
	}
	if age > time.Minute {
		googleKeysFetched = time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, googleCertsURL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var set struct {
			Keys []struct{ Kid, N, E string } `json:"keys"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil || resp.StatusCode != http.StatusOK {
			return nil, errors.New("could not load Google keys")
		}
		keys := map[string]*rsa.PublicKey{}
		for _, k := range set.Keys {
			n, err1 := base64.RawURLEncoding.DecodeString(k.N)
			e, err2 := base64.RawURLEncoding.DecodeString(k.E)
			if err1 == nil && err2 == nil {
				keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
			}
		}
		googleKeys = keys
	}
	if k, ok := googleKeys[kid]; ok {
		return k, nil
	}
	return nil, errors.New("unknown Google key")
}

type googleIdentity struct {
	Sub, Email, Name string
}

func (app *App) verifyGoogleToken(ctx context.Context, token string) (googleIdentity, error) {
	var id googleIdentity
	bad := errors.New("invalid Google token")
	clientID := googleClientID()
	parts := strings.Split(token, ".")
	if clientID == "" || len(parts) != 3 {
		return id, bad
	}
	var header struct{ Alg, Kid string }
	var claims struct {
		Iss, Aud, Sub, Email, Name string
		Exp, Iat                   int64
		EmailVerified              any `json:"email_verified"`
	}
	for i, v := range []any{&header, &claims} {
		raw, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil || json.Unmarshal(raw, v) != nil {
			return id, bad
		}
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || header.Alg != "RS256" {
		return id, bad
	}
	key, err := googleKeyFn(ctx, header.Kid)
	if err != nil {
		return id, err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig) != nil {
		return id, bad
	}
	now := nowFn().Unix()
	verified := claims.EmailVerified == true || claims.EmailVerified == "true"
	if (claims.Iss != "accounts.google.com" && claims.Iss != "https://accounts.google.com") ||
		claims.Aud != clientID || claims.Sub == "" || now > claims.Exp+60 || claims.Iat > now+300 || !verified {
		return id, bad
	}
	id.Sub, id.Name = claims.Sub, claims.Name
	id.Email = strings.ToLower(strings.TrimSpace(claims.Email))
	if !validEmail(id.Email) {
		return id, bad
	}
	return id, nil
}

// GET /api/auth/config (public)
func (app *App) handleAuthConfig(w http.ResponseWriter, r *http.Request) {
	var clientID any
	if c := googleClientID(); c != "" {
		clientID = c
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"google_client_id": clientID,
		"signup_enabled":   parseBoolDefault(os.Getenv("SIGNUP_ENABLED"), true),
	})
}

// POST /api/auth/google {credential, code?} signs in, or creates a household.
func (app *App) handleGoogleLogin(w http.ResponseWriter, r *http.Request) {
	if googleClientID() == "" {
		jsonError(w, http.StatusNotFound, "Google sign-in is not set up on this server")
		return
	}
	if ipRateLimited("google:" + clientIP(r)) {
		jsonError(w, http.StatusTooManyRequests, "too many attempts, try again in a few minutes")
		return
	}
	var d struct {
		Credential string `json:"credential"`
		Code       string `json:"code"`
	}
	_ = decodeJSON(r, &d)
	ctx := r.Context()
	id, err := app.verifyGoogleToken(ctx, d.Credential)
	if err != nil {
		jsonError(w, http.StatusUnauthorized, "Google sign-in failed, please try again")
		return
	}
	var memberID, accountID int64
	var role, name string
	var disabled bool
	const sel = "SELECT m.id, m.account_id, m.role, COALESCE(NULLIF(m.display_name,''), m.email), u.is_disabled FROM members m JOIN users u ON u.id=m.account_id "
	err = app.DB.QueryRow(ctx, sel+"WHERE m.google_sub=$1", id.Sub).Scan(&memberID, &accountID, &role, &name, &disabled)
	created := false
	if err != nil {
		// Link by email only when that address was already proven to us,
		// otherwise whoever registered it first could keep a way in.
		var verifiedOwner bool
		var linked *string
		err = app.DB.QueryRow(ctx, "SELECT m.id, m.account_id, m.role, COALESCE(NULLIF(m.display_name,''), m.email), u.is_disabled, "+
			"m.role='owner' AND u.is_verified, m.google_sub FROM members m JOIN users u ON u.id=m.account_id WHERE m.email=$1", id.Email).
			Scan(&memberID, &accountID, &role, &name, &disabled, &verifiedOwner, &linked)
		switch {
		case err == nil && (!verifiedOwner || linked != nil):
			jsonError(w, http.StatusConflict, "That email already has a Kinkit login. Sign in with your password, then connect Google in Settings.")
			return
		case err == nil:
			if _, err := app.DB.Exec(ctx, "UPDATE members SET google_sub=$1 WHERE id=$2", id.Sub, memberID); err != nil {
				dbError(w, err)
				return
			}
			_, _ = app.DB.Exec(ctx, "UPDATE users SET google_sub=$1 WHERE id=$2", id.Sub, accountID)
		default:
			if !parseBoolDefault(os.Getenv("SIGNUP_ENABLED"), true) {
				jsonError(w, http.StatusForbidden, "new sign-ups are closed on this server")
				return
			}
			accountID, memberID, name, err = app.createGoogleHousehold(ctx, id)
			if err != nil {
				jsonError(w, http.StatusConflict, "email already registered")
				return
			}
			role, created = roleOwner, true
		}
	}
	if disabled {
		jsonError(w, http.StatusForbidden, "account disabled")
		return
	}
	if !app.requireSecondFactor(w, r, memberID, d.Code) {
		return
	}
	if err := setSessionMember(w, r, accountID, memberID, role, name, app.memberSessionVersion(ctx, memberID)); err != nil {
		jsonError(w, http.StatusInternalServerError, "session error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "display_name": name, "role": role, "created": created})
}

func (app *App) createGoogleHousehold(ctx context.Context, id googleIdentity) (accountID, memberID int64, name string, err error) {
	name = strings.TrimSpace(id.Name)
	if name == "" {
		name = strings.SplitN(id.Email, "@", 2)[0]
	}
	tx, err := app.DB.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, "INSERT INTO users (email, google_sub, display_name, is_verified) VALUES ($1,$2,$3,TRUE) RETURNING id",
		id.Email, id.Sub, name).Scan(&accountID)
	if err == nil {
		err = tx.QueryRow(ctx, "INSERT INTO members (account_id, email, google_sub, display_name, role) VALUES ($1,$2,$3,$4,'owner') RETURNING id",
			accountID, id.Email, id.Sub, name).Scan(&memberID)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err == nil {
		err = seedDefaults(ctx, app, accountID)
	}
	return
}

// POST /api/me/google {credential, password}: connect Google to this login.
func (app *App) handleGoogleLink(w http.ResponseWriter, r *http.Request) {
	me, ok := requireMember(w, r)
	if !ok {
		return
	}
	var d reauthBody
	_ = decodeJSON(r, &d)
	// password, so a borrowed open session can't add its own Google account
	if !app.confirmIdentity(w, r, me.ID, d.Password, "") {
		return
	}
	ctx := r.Context()
	id, err := app.verifyGoogleToken(ctx, d.Credential)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Google sign-in failed, please try again")
		return
	}
	if _, err := app.DB.Exec(ctx, "UPDATE members SET google_sub=$1 WHERE id=$2", id.Sub, me.ID); err != nil {
		if isUniqueViolation(err) {
			jsonError(w, http.StatusConflict, "that Google account is connected to another login")
			return
		}
		dbError(w, err)
		return
	}
	if me.Role == roleOwner {
		_, _ = app.DB.Exec(ctx, "UPDATE users SET google_sub=$1 WHERE id=$2", id.Sub, me.AccountID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (app *App) handleGoogleUnlink(w http.ResponseWriter, r *http.Request) {
	me, ok := requireMember(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	tag, err := app.DB.Exec(ctx, "UPDATE members SET google_sub=NULL WHERE id=$1 AND password_hash IS NOT NULL", me.ID)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		jsonError(w, http.StatusConflict, "set a password first (use Forgot password), or you would be locked out")
		return
	}
	if me.Role == roleOwner {
		_, _ = app.DB.Exec(ctx, "UPDATE users SET google_sub=NULL WHERE id=$1", me.AccountID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

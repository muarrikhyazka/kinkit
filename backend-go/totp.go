package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Two-step sign-in: RFC 6238 codes (SHA-1, 6 digits, 30s) plus one-time
// recovery codes.

const recoveryCodeCount = 10

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

func randomB32(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return b32.EncodeToString(b), nil
}

func normalizeCode(c string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(c))
}

func hashCode(c string) string {
	sum := sha256.Sum256([]byte(c))
	return hex.EncodeToString(sum[:])
}

// matchStep returns the time step code is valid for, allowing one step of clock drift.
func matchStep(secretB32, code string) (int64, bool) {
	secret, err := b32.DecodeString(secretB32)
	if err != nil {
		return 0, false
	}
	now := nowFn().Unix() / 30
	for _, step := range []int64{now - 1, now, now + 1} {
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// checkSecondFactor accepts a current TOTP code (once) or an unused recovery code.
func (app *App) checkSecondFactor(ctx context.Context, memberID int64, code string) bool {
	code = normalizeCode(code)
	var secret *string
	if err := app.DB.QueryRow(ctx, "SELECT totp_secret FROM members WHERE id=$1", memberID).Scan(&secret); err != nil || secret == nil {
		return false
	}
	if len(code) == 6 {
		step, ok := matchStep(*secret, code)
		if !ok {
			return false
		}
		tag, err := app.DB.Exec(ctx, "UPDATE members SET totp_last_step=$1 WHERE id=$2 AND totp_last_step<$1", step, memberID)
		return err == nil && tag.RowsAffected() == 1
	}
	tag, err := app.DB.Exec(ctx, "DELETE FROM member_recovery_codes WHERE member_id=$1 AND code_hash=$2", memberID, hashCode(code))
	return err == nil && tag.RowsAffected() == 1
}

func twoFactorError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg, "two_factor_required": true})
}

// requireSecondFactor writes the response and returns false when the member has
// two-step sign-in on and code doesn't satisfy it.
func (app *App) requireSecondFactor(w http.ResponseWriter, r *http.Request, memberID int64, code string) bool {
	var enabled bool
	if err := app.DB.QueryRow(r.Context(), "SELECT totp_enabled FROM members WHERE id=$1", memberID).Scan(&enabled); err != nil {
		dbError(w, err)
		return false
	}
	if !enabled {
		return true
	}
	if strings.TrimSpace(code) == "" {
		twoFactorError(w, http.StatusUnauthorized, "Two-step sign-in is on. Enter the code from your authenticator app (update Kinkit if there is no code field).")
		return false
	}
	if rateLimited("totp:" + strconv.FormatInt(memberID, 10)) {
		twoFactorError(w, http.StatusTooManyRequests, "too many attempts, try again in a few minutes")
		return false
	}
	if !app.checkSecondFactor(r.Context(), memberID, code) {
		twoFactorError(w, http.StatusUnauthorized, "that code is wrong or already used")
		return false
	}
	rateLimitMu.Lock()
	delete(rateLimitHits, "totp:"+strconv.FormatInt(memberID, 10))
	rateLimitMu.Unlock()
	return true
}

// POST /api/me/2fa/setup {password|credential} -> {secret, otpauth_url}
func (app *App) handle2FASetup(w http.ResponseWriter, r *http.Request) {
	me, _, ok := app.requireReauth(w, r)
	if !ok {
		return
	}
	secret, err := randomB32(20)
	if err != nil {
		dbError(w, err)
		return
	}
	var email string
	err = app.DB.QueryRow(r.Context(),
		"UPDATE members SET totp_secret=$1 WHERE id=$2 AND NOT totp_enabled RETURNING email", secret, me.ID).Scan(&email)
	if err != nil {
		jsonError(w, http.StatusConflict, "two-step sign-in is already on")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret": secret,
		"otpauth_url": "otpauth://totp/" + url.PathEscape("Kinkit:"+email) + "?" +
			url.Values{"secret": {secret}, "issuer": {"Kinkit"}}.Encode(),
	})
}

// POST /api/me/2fa/enable {code} -> {recovery_codes}; other devices are signed out.
func (app *App) handle2FAEnable(w http.ResponseWriter, r *http.Request) {
	me, ok := requireMember(w, r)
	if !ok {
		return
	}
	var d struct {
		Code string `json:"code"`
	}
	_ = decodeJSON(r, &d)
	if rateLimited("totp:" + strconv.FormatInt(me.ID, 10)) {
		jsonError(w, http.StatusTooManyRequests, "too many attempts, try again in a few minutes")
		return
	}
	ctx := r.Context()
	var secret *string
	var enabled bool
	if err := app.DB.QueryRow(ctx, "SELECT totp_secret, totp_enabled FROM members WHERE id=$1", me.ID).Scan(&secret, &enabled); err != nil {
		dbError(w, err)
		return
	}
	if enabled || secret == nil {
		jsonError(w, http.StatusConflict, "start setup first")
		return
	}
	step, ok := matchStep(*secret, normalizeCode(d.Code))
	if !ok {
		jsonError(w, http.StatusBadRequest, "that code is wrong")
		return
	}
	codes := make([]string, recoveryCodeCount)
	tx, err := app.DB.Begin(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "DELETE FROM member_recovery_codes WHERE member_id=$1", me.ID); err != nil {
		dbError(w, err)
		return
	}
	for i := range codes {
		raw, err := randomB32(10)
		if err != nil {
			dbError(w, err)
			return
		}
		codes[i] = raw[:5] + "-" + raw[5:10]
		if _, err := tx.Exec(ctx, "INSERT INTO member_recovery_codes (member_id, code_hash) VALUES ($1,$2)", me.ID, hashCode(raw[:10])); err != nil {
			dbError(w, err)
			return
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE members SET totp_enabled=TRUE, totp_last_step=$1 WHERE id=$2", step, me.ID); err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		dbError(w, err)
		return
	}
	if !app.signOutOthers(w, r, me.ID) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "recovery_codes": codes})
}

// POST /api/me/2fa/disable {password|credential, code}
func (app *App) handle2FADisable(w http.ResponseWriter, r *http.Request) {
	me, body, ok := app.requireReauth(w, r)
	if !ok {
		return
	}
	// 400, not 401: clients treat 401 as an expired session
	if rateLimited("totp:" + strconv.FormatInt(me.ID, 10)) {
		jsonError(w, http.StatusTooManyRequests, "too many attempts, try again in a few minutes")
		return
	}
	if !app.checkSecondFactor(r.Context(), me.ID, body.Code) {
		jsonError(w, http.StatusBadRequest, "that code is wrong or already used")
		return
	}
	if err := app.clearTOTP(r.Context(), me.ID); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (app *App) clearTOTP(ctx context.Context, memberID int64) error {
	_, err := app.DB.Exec(ctx, "UPDATE members SET totp_enabled=FALSE, totp_secret=NULL, totp_last_step=0 WHERE id=$1", memberID)
	if err == nil {
		_, err = app.DB.Exec(ctx, "DELETE FROM member_recovery_codes WHERE member_id=$1", memberID)
	}
	return err
}

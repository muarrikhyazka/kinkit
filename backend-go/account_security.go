package main

import (
	"context"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func RegisterAccountRoutes(r chi.Router, app *App) {
	r.Get("/auth/config", app.handleAuthConfig)
	r.Post("/auth/google", app.handleGoogleLogin)
	r.Post("/me/google", app.handleGoogleLink)
	r.Delete("/me/google", app.handleGoogleUnlink)
	r.Post("/me/2fa/setup", app.handle2FASetup)
	r.Post("/me/2fa/enable", app.handle2FAEnable)
	r.Post("/me/2fa/disable", app.handle2FADisable)
	r.Post("/me/sign-out-everywhere", app.handleSignOutEverywhere)
	r.Post("/family/transfer-admin", app.handleTransferAdmin)
	r.Post("/import/all", app.handleRestore)
}

type reauthBody struct {
	Password   string `json:"password"`
	Credential string `json:"credential"` // fresh Google ID token, for logins without a password
	Code       string `json:"code"`
	MemberID   int64  `json:"member_id"`
}

// reauth proves the person at the keyboard is still this member.
func (app *App) reauth(ctx context.Context, memberID int64, password, credential string) bool {
	var hash, sub *string
	if err := app.DB.QueryRow(ctx, "SELECT password_hash, google_sub FROM members WHERE id=$1", memberID).Scan(&hash, &sub); err != nil {
		return false
	}
	if credential != "" {
		id, err := app.verifyGoogleToken(ctx, credential)
		return err == nil && sub != nil && id.Sub == *sub
	}
	if hash == nil {
		return false
	}
	ok, _ := verifyPasswordHash(*hash, password)
	return ok
}

// confirmIdentity rate-limits and checks reauth, writing the error itself.
// It answers 400, not 401, which clients treat as an expired session.
func (app *App) confirmIdentity(w http.ResponseWriter, r *http.Request, memberID int64, password, credential string) bool {
	if ipRateLimited("reauth:" + strconv.FormatInt(memberID, 10)) {
		jsonError(w, http.StatusTooManyRequests, "too many attempts, try again in a few minutes")
		return false
	}
	if !app.reauth(r.Context(), memberID, password, credential) {
		jsonError(w, http.StatusBadRequest, "wrong password")
		return false
	}
	return true
}

func (app *App) requireReauth(w http.ResponseWriter, r *http.Request) (memberInfo, reauthBody, bool) {
	var d reauthBody
	me, ok := requireMember(w, r)
	if !ok {
		return me, d, false
	}
	_ = decodeJSON(r, &d)
	return me, d, app.confirmIdentity(w, r, me.ID, d.Password, d.Credential)
}

// signOutOthers ends every other session of this member and keeps this one.
func (app *App) signOutOthers(w http.ResponseWriter, r *http.Request, memberID int64) bool {
	version, err := app.revokeSessions(r.Context(), memberID)
	if err != nil {
		dbError(w, err)
		return false
	}
	s := getSession(r)
	s.Values["sv"] = version
	if err := s.Save(r, w); err != nil {
		jsonError(w, http.StatusInternalServerError, "session error")
		return false
	}
	return true
}

func (app *App) handleSignOutEverywhere(w http.ResponseWriter, r *http.Request) {
	me, ok := requireMember(w, r)
	if !ok {
		return
	}
	if app.signOutOthers(w, r, me.ID) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// POST /api/family/transfer-admin {member_id, password|credential}: the family
// admin hands the role to another member and becomes a parent.
func (app *App) handleTransferAdmin(w http.ResponseWriter, r *http.Request) {
	me, ok := requireMember(w, r)
	if !ok {
		return
	}
	if me.Role != roleOwner {
		jsonError(w, http.StatusForbidden, "only the family admin can do that")
		return
	}
	var d reauthBody
	_ = decodeJSON(r, &d)
	if !app.confirmIdentity(w, r, me.ID, d.Password, d.Credential) {
		return
	}
	if d.MemberID == me.ID {
		jsonError(w, http.StatusBadRequest, "you are already the family admin")
		return
	}
	ctx := r.Context()
	tx, err := app.DB.Begin(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var email string
	var hash, display, sub *string
	err = tx.QueryRow(ctx, "SELECT email, password_hash, display_name, google_sub FROM members WHERE id=$1 AND account_id=$2 FOR UPDATE", d.MemberID, me.AccountID).
		Scan(&email, &hash, &display, &sub)
	if err != nil {
		jsonError(w, http.StatusNotFound, "member not found")
		return
	}
	if hash == nil && sub == nil {
		jsonError(w, http.StatusBadRequest, "that member has no way to sign in yet; set a password first")
		return
	}
	// one owner per household, so demote first
	_, err = tx.Exec(ctx, "UPDATE members SET role='parent' WHERE id=$1", me.ID)
	if err == nil {
		_, err = tx.Exec(ctx, "UPDATE members SET role='owner' WHERE id=$1", d.MemberID)
	}
	if err == nil { // the account row mirrors the owner's sign-in details
		_, err = tx.Exec(ctx, "UPDATE users SET email=$1, password_hash=$2, display_name=$3, google_sub=$4, is_verified=FALSE, verification_token=NULL WHERE id=$5",
			email, hash, display, sub, me.AccountID)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		if isUniqueViolation(err) {
			jsonError(w, http.StatusConflict, "that email is already used by another household")
			return
		}
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

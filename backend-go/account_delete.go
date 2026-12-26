package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// deleteHousehold removes an account, everything in it and its uploaded files.
func (app *App) deleteHousehold(ctx context.Context, uid int64) error {
	// members and most newer tables cascade from users; these do not.
	tables := []string{"user_points", "spending", "budget_income", "budget_expense", "savings_list", "assets", "asset_target",
		"accounts", "categories", "income_sources", "integrations", "reminder_schedules",
		"mandatory_ingredients", "category_keywords"}
	tx, err := app.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, t := range tables {
		if _, err := tx.Exec(ctx, "DELETE FROM "+t+" WHERE account_id=$1", uid); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, "DELETE FROM password_resets WHERE user_id=$1", uid); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM users WHERE id=$1", uid); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, dir := range []string{"receipts", "chores"} {
		if err := os.RemoveAll(filepath.Join(dataDir(), dir, strconv.FormatInt(uid, 10))); err != nil {
			log.Printf("remove uploads for account %d: %v", uid, err)
		}
	}
	// running bots drop the household's tokens
	if err := bumpIntegrationsVersion(ctx, app); err != nil {
		log.Printf("bump integrations version: %v", err)
	}
	return nil
}

// DELETE /api/me {password|credential}: the family admin deletes the whole household;
// anyone else deletes only their own login.
func (app *App) handleDeleteMe(w http.ResponseWriter, r *http.Request) {
	me, ok := requireMember(w, r)
	if !ok {
		return
	}
	if me.ID == 0 {
		jsonError(w, http.StatusBadRequest, "please log in again first")
		return
	}
	var d reauthBody
	_ = decodeJSON(r, &d)
	ctx := r.Context()
	var isAdmin bool
	if err := app.DB.QueryRow(ctx, "SELECT is_admin FROM users WHERE id=$1", me.AccountID).Scan(&isAdmin); err != nil {
		dbError(w, err)
		return
	}
	if !app.confirmIdentity(w, r, me.ID, d.Password, d.Credential) {
		return
	}
	deleted := "member"
	if me.Role == roleOwner {
		if isAdmin {
			jsonError(w, http.StatusConflict, "this account runs the server; another platform admin has to remove its admin rights first")
			return
		}
		if err := app.deleteHousehold(ctx, me.AccountID); err != nil {
			dbError(w, err)
			return
		}
		deleted = "household"
	} else if _, err := app.DB.Exec(ctx, "DELETE FROM members WHERE id=$1 AND account_id=$2 AND role<>'owner'", me.ID, me.AccountID); err != nil {
		dbError(w, err)
		return
	}
	_ = clearSession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted})
}

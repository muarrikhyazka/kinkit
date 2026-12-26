package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Restore from the JSON export. It replaces the household's data in the tables
// below; logins, settings, chat connections and history (points, chore
// completions, photos) are not touched or brought back.

type restoreTable struct {
	name     string
	refs     map[string]string // column -> earlier table whose new ids it points at
	members  []string          // columns (or id arrays) naming members
	required []string          // skip the row when one of these can't be resolved
}

// Parents come before children; deletion runs in reverse.
var restoreTables = []restoreTable{
	{name: "accounts"},
	{name: "categories"},
	{name: "income_sources"},
	{name: "budget_income", refs: map[string]string{"source_id": "income_sources"}, required: []string{"source_id"}},
	{name: "budget_expense", refs: map[string]string{"category_id": "categories"}, required: []string{"category_id"}},
	{name: "spending", refs: map[string]string{"category_id": "categories"}, members: []string{"member_id"}},
	{name: "assets", refs: map[string]string{"account_ref": "accounts"}},
	{name: "asset_target"},
	{name: "savings_list"},
	{name: "recurring_transactions", refs: map[string]string{"category_id": "categories"}},
	{name: "income_entries", refs: map[string]string{"source_id": "income_sources"}},
	{name: "savings_goals", refs: map[string]string{"category_id": "categories", "asset_ids": "assets"}},
	{name: "bills"},
	{name: "bill_payments", refs: map[string]string{"bill_id": "bills"}, members: []string{"member_id"}, required: []string{"bill_id"}},
	{name: "reminders", members: []string{"assignee_id", "created_by", "escalate_to"}},
	{name: "chores", members: []string{"member_id", "created_by", "rotation_member_ids"}},
	{name: "shopping_lists"},
	{name: "staples", refs: map[string]string{"list_id": "shopping_lists"}, required: []string{"list_id"}},
	{name: "shopping_items", refs: map[string]string{"list_id": "shopping_lists", "category_id": "categories", "staple_id": "staples"},
		members: []string{"checked_by", "added_by"}, required: []string{"list_id"}},
	{name: "activities", members: []string{"created_by", "attendee_ids"}},
	{name: "mandatory_ingredients"},
	{name: "category_keywords"},
}

// An export without these is not one we can safely replace from.
var restoreCore = []string{"accounts", "categories", "income_sources", "budget_income", "budget_expense", "spending", "assets", "recurring_transactions"}

const maxRestoreRows = 100_000

type restoreFile struct {
	Format string                      `json:"format"`
	Tables map[string][]map[string]any `json:"tables"`
}

type restoreError struct{ msg string }

func (e restoreError) Error() string { return e.msg }

// POST /api/import/all, multipart: file, password (or credential), replace=true
// when the household already has entries. Family admin only.
func (app *App) handleRestore(w http.ResponseWriter, r *http.Request) {
	me, ok := requireMember(w, r)
	if !ok {
		return
	}
	if me.Role != roleOwner {
		jsonError(w, http.StatusForbidden, "only the family admin can restore a backup")
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "attach the export file (up to 10 MB)")
		return
	}
	defer f.Close()
	if !app.confirmIdentity(w, r, me.ID, r.FormValue("password"), r.FormValue("credential")) {
		return
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "could not read the file")
		return
	}
	var file restoreFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&file) != nil || file.Format != "kinkit-export-v1" {
		jsonError(w, http.StatusBadRequest, "that is not a Kinkit JSON export")
		return
	}
	total := 0
	for _, rows := range file.Tables {
		total += len(rows)
	}
	for _, t := range restoreCore {
		if _, ok := file.Tables[t]; !ok {
			jsonError(w, http.StatusBadRequest, "the export is incomplete (missing "+t+")")
			return
		}
	}
	if total > maxRestoreRows {
		jsonError(w, http.StatusBadRequest, "the export is too large")
		return
	}
	ctx := r.Context()
	if r.FormValue("replace") != "true" {
		var has bool
		if err := app.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM spending WHERE account_id=$1)
			OR EXISTS(SELECT 1 FROM income_entries WHERE account_id=$1) OR EXISTS(SELECT 1 FROM bills WHERE account_id=$1)`, me.AccountID).Scan(&has); err != nil {
			dbError(w, err)
			return
		}
		if has {
			jsonError(w, http.StatusConflict, "this household already has entries; confirm that you want to replace them")
			return
		}
	}
	counts, err := app.restore(ctx, me.AccountID, file)
	if err != nil {
		if e, ok := err.(restoreError); ok {
			jsonError(w, http.StatusBadRequest, e.msg)
			return
		}
		dbError(w, err)
		return
	}
	// receipts belonged to the replaced entries and can't be reattached
	if err := os.RemoveAll(filepath.Join(dataDir(), "receipts", strconv.FormatInt(me.AccountID, 10))); err != nil {
		log.Printf("restore: remove receipts for account %d: %v", me.AccountID, err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restored": counts})
}

func (app *App) restore(ctx context.Context, aid int64, file restoreFile) (map[string]int, error) {
	known, err := app.exportTables(ctx)
	if err != nil {
		return nil, err
	}
	columns := map[string][]string{}
	for _, t := range known {
		columns[t.name] = t.cols
	}
	members, err := app.restoreMemberMap(ctx, aid, file.Tables["members"])
	if err != nil {
		return nil, err
	}
	tx, err := app.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// only tables the file carries are replaced, so an older export keeps newer data
	for i := len(restoreTables) - 1; i >= 0; i-- {
		name := restoreTables[i].name
		if _, ok := file.Tables[name]; !ok {
			continue
		}
		if _, err := tx.Exec(ctx, "DELETE FROM "+pgx.Identifier{name}.Sanitize()+" WHERE account_id=$1", aid); err != nil {
			return nil, err
		}
	}
	ids := map[string]map[string]int64{"members": members}
	counts := map[string]int{}
	for _, t := range restoreTables {
		ids[t.name] = map[string]int64{}
		for _, row := range file.Tables[t.name] {
			old := fmt.Sprint(row["id"])
			values, ok := remapRow(t, row, ids, columns[t.name])
			if !ok {
				continue
			}
			values["account_id"] = aid
			switch t.name {
			case "reminders": // schedule from now instead of replaying the past
				delete(values, "materialized_until")
				delete(values, "schedule_from")
			}
			cols := make([]string, 0, len(values))
			for c := range values {
				cols = append(cols, pgx.Identifier{c}.Sanitize())
			}
			slices.Sort(cols)
			list := strings.Join(cols, ",")
			table := pgx.Identifier{t.name}.Sanitize()
			body, err := json.Marshal(values)
			if err != nil {
				return nil, err
			}
			var newID int64
			err = tx.QueryRow(ctx, "INSERT INTO "+table+" ("+list+") SELECT "+list+" FROM json_populate_record(NULL::"+table+", $1::json) RETURNING id", string(body)).Scan(&newID)
			if err != nil {
				log.Printf("restore account %d, table %s: %v", aid, t.name, err)
				return nil, restoreError{"the export has an entry in " + t.name + " that can't be restored; nothing was changed"}
			}
			ids[t.name][old] = newID
			counts[t.name]++
		}
	}
	return counts, tx.Commit(ctx)
}

// restoreMemberMap matches the export's members to current logins by email.
func (app *App) restoreMemberMap(ctx context.Context, aid int64, exported []map[string]any) (map[string]int64, error) {
	rows, err := app.DB.Query(ctx, "SELECT id, email FROM members WHERE account_id=$1", aid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byEmail := map[string]int64{}
	for rows.Next() {
		var id int64
		var email string
		if err := rows.Scan(&id, &email); err != nil {
			return nil, err
		}
		byEmail[email] = id
	}
	out := map[string]int64{}
	for _, m := range exported {
		email, _ := m["email"].(string)
		if id, ok := byEmail[email]; ok {
			out[fmt.Sprint(m["id"])] = id
		}
	}
	return out, rows.Err()
}

// remapRow keeps known columns and rewrites every id to one created in this
// restore (or a member of this household); anything else becomes NULL, so a
// file can never point at another household's rows.
func remapRow(t restoreTable, row map[string]any, ids map[string]map[string]int64, allowed []string) (map[string]any, bool) {
	refs := map[string]string{}
	for c, table := range t.refs {
		refs[c] = table
	}
	for _, c := range t.members {
		refs[c] = "members"
	}
	out := map[string]any{}
	for _, c := range allowed {
		v, present := row[c]
		if !present || c == "id" || c == "account_id" {
			continue
		}
		if table, isRef := refs[c]; isRef {
			switch x := v.(type) {
			case []any:
				list := []int64{}
				for _, item := range x {
					if id, ok := ids[table][fmt.Sprint(item)]; ok {
						list = append(list, id)
					}
				}
				v = list
			default:
				if id, ok := ids[table][fmt.Sprint(x)]; ok && x != nil {
					v = id
				} else {
					v = nil
				}
			}
		}
		out[c] = v
	}
	for _, c := range t.required {
		if out[c] == nil {
			return nil, false
		}
	}
	return out, true
}

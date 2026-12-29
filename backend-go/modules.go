package main

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
)

// Features a family can switch off (Settings > Features). Turning one off
// hides it and stops its messages; its data is kept and its API still works,
// so this is a display preference and not an access rule.
//
// users.disabled_modules holds the switched-off keys, so new features start on.
var moduleKeys = []string{"money", "bills", "savings", "calendar", "reminders", "chores", "leaderboard", "lists", "meals", "widgets"}

var moduleLabels = map[string]string{
	"money": "Money", "bills": "Bills", "savings": "Savings", "calendar": "Calendar", "reminders": "Reminders",
	"chores": "Chores", "leaderboard": "Leaderboard", "lists": "Lists", "meals": "Meals", "widgets": "Widgets",
}

var (
	todayModules  = map[string]string{"reminders": "reminders", "coming_up": "reminders", "activities": "calendar", "chores": "chores", "lists": "lists", "bills": "bills", "budget": "money", "meal_requests": "meals"}
	widgetModules = map[string]string{"agenda": "calendar", "reminders": "reminders", "chores": "chores", "lists": "lists", "meals": "meals", "meal_requests": "meals", "budget": "money", "goals": "savings", "family": "leaderboard"}
	botModules    = []struct{ prefix, module string }{
		{"/api/bot/spending", "money"}, {"/api/bot/keywords", "money"},
		{"/api/bot/reminders", "reminders"}, {"/api/bot/chores", "chores"}, {"/api/bot/lists", "lists"},
		{"/api/bot/meal-", "meals"}, {"/api/bot/ingredients", "meals"},
	}
)

// moduleOnSQL is a WHERE clause on users alias u; module is always a constant.
func moduleOnSQL(module string) string {
	return "NOT ('" + module + "' = ANY(string_to_array(u.disabled_modules, ',')))"
}

// disabledModules returns the switched-off keys in moduleKeys order. A lookup
// error counts as "everything on".
func (app *App) disabledModules(ctx context.Context, aid int64) []string {
	var stored string
	_ = app.DB.QueryRow(ctx, "SELECT disabled_modules FROM users WHERE id=$1", aid).Scan(&stored)
	off := strings.Split(stored, ",")
	out := []string{}
	for _, k := range moduleKeys {
		if slices.Contains(off, k) {
			out = append(out, k)
		}
	}
	return out
}

func (app *App) moduleOn(ctx context.Context, aid int64, module string) bool {
	return !slices.Contains(app.disabledModules(ctx, aid), module)
}

func botModuleFor(path string) string {
	for _, b := range botModules {
		if strings.HasPrefix(path, b.prefix) {
			return b.module
		}
	}
	return ""
}

func RegisterModuleRoutes(r chi.Router, app *App) {
	r.Put("/family/modules", app.handleSetModules)
}

// PUT /api/family/modules {"disabled": ["meals", ...]} -> {"disabled_modules": [...]}
func (app *App) handleSetModules(w http.ResponseWriter, r *http.Request) {
	me, ok := requireMember(w, r)
	if !ok {
		return
	}
	if !canManageFamily(me.Role) {
		jsonError(w, http.StatusForbidden, "only the family admin and parents can change features")
		return
	}
	var d struct {
		Disabled *[]string `json:"disabled"`
	}
	if err := decodeJSON(r, &d); err != nil || d.Disabled == nil {
		jsonError(w, http.StatusBadRequest, "disabled must be a list of features")
		return
	}
	for _, k := range *d.Disabled {
		if moduleLabels[k] == "" {
			jsonError(w, http.StatusBadRequest, "unknown feature: "+clip(k, 40))
			return
		}
	}
	if _, err := app.DB.Exec(r.Context(), "UPDATE users SET disabled_modules=$1 WHERE id=$2", strings.Join(*d.Disabled, ","), me.AccountID); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"disabled_modules": app.disabledModules(r.Context(), me.AccountID)})
}

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

const maxEventRunes = 60

var errEventTooLong = fmt.Errorf("event name is too long (max %d characters)", maxEventRunes)

func writeEventError(w http.ResponseWriter, err error) {
	if errors.Is(err, errEventTooLong) {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	dbError(w, err)
}

// resolveEvent tidies a typed event name and reuses the spelling already in
// the account, so "bali trip" and "Bali Trip" stay one group. Empty is NULL.
func (app *App) resolveEvent(ctx context.Context, aid int64, raw string) (*string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(name) > maxEventRunes {
		return nil, errEventTooLong
	}
	var existing string
	err := app.DB.QueryRow(ctx,
		"SELECT COALESCE((SELECT event FROM spending WHERE account_id=$1 AND lower(event)=lower($2) ORDER BY id LIMIT 1), $2)",
		aid, name).Scan(&existing)
	if err != nil {
		return nil, err
	}
	return &existing, nil
}

type eventTotal struct {
	Name  string `json:"name"`
	Total int64  `json:"total"`
	Count int64  `json:"count"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type eventCategory struct {
	CategoryName string `json:"category_name"`
	Total        int64  `json:"total"`
}

type eventDay struct {
	Date  string `json:"date"`
	Total int64  `json:"total"`
}

// GET /api/report/events?event=<name> - every event with its total (newest
// first), plus the category and day breakdown of the chosen one.
func (app *App) handleReportEvents(w http.ResponseWriter, r *http.Request) {
	aid, ok := app.requireAccount(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	event := strings.TrimSpace(r.URL.Query().Get("event"))

	q, args := appendCeiling("SELECT event, SUM(amount), COUNT(*), MIN(tx_date)::text, MAX(tx_date)::text FROM spending WHERE account_id=$1 AND event IS NOT NULL",
		[]any{aid}, r, "amount")
	rows, err := app.DB.Query(ctx, q+" GROUP BY event ORDER BY MAX(tx_date) DESC, event", args...)
	if err != nil {
		dbError(w, err)
		return
	}
	defer rows.Close()
	events := []eventTotal{}
	for rows.Next() {
		var e eventTotal
		if err := rows.Scan(&e.Name, &e.Total, &e.Count, &e.From, &e.To); err != nil {
			dbError(w, err)
			return
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		dbError(w, err)
		return
	}
	rows.Close()

	byCategory := []eventCategory{}
	byDate := []eventDay{}
	if event != "" {
		q, args = appendCeiling("SELECT COALESCE(c.name, sp.category_name, 'Other'), SUM(sp.amount) FROM spending sp "+
			"LEFT JOIN categories c ON c.id=sp.category_id WHERE sp.account_id=$1 AND sp.event=$2", []any{aid, event}, r, "sp.amount")
		cats, err := app.DB.Query(ctx, q+" GROUP BY 1 ORDER BY 2 DESC, 1", args...)
		if err != nil {
			dbError(w, err)
			return
		}
		defer cats.Close()
		for cats.Next() {
			var c eventCategory
			if err := cats.Scan(&c.CategoryName, &c.Total); err != nil {
				dbError(w, err)
				return
			}
			byCategory = append(byCategory, c)
		}
		if err := cats.Err(); err != nil {
			dbError(w, err)
			return
		}
		cats.Close()

		q, args = appendCeiling("SELECT tx_date::text, SUM(amount) FROM spending WHERE account_id=$1 AND event=$2", []any{aid, event}, r, "amount")
		days, err := app.DB.Query(ctx, q+" GROUP BY tx_date ORDER BY tx_date", args...)
		if err != nil {
			dbError(w, err)
			return
		}
		defer days.Close()
		for days.Next() {
			var d eventDay
			if err := days.Scan(&d.Date, &d.Total); err != nil {
				dbError(w, err)
				return
			}
			byDate = append(byDate, d)
		}
		if err := days.Err(); err != nil {
			dbError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events, "by_category": byCategory, "by_date": byDate})
}

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// Bills and debts: money the household owes (bill, debt) or is owed (loan).

func init() {
	registerTodayProvider("bills", 40, todayBillsProvider)
}

func RegisterBillRoutes(r chi.Router, app *App) {
	r.Get("/bills", app.handleListBills)
	r.Post("/bills", app.moneyIn(app.handleAddBill, "amount"))
	r.Patch("/bills/{id}", app.moneyIn(app.handleUpdateBill, "amount"))
	r.Delete("/bills/{id}", app.handleDeleteBill)
	r.Get("/bills/{id}/payments", app.handleListBillPayments)
	r.Post("/bills/{id}/payments", app.moneyIn(app.handlePayBill, "amount"))
	r.Delete("/bills/{id}/payments/{pid}", app.handleUndoBillPayment)
}

type bill struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Amount        int64   `json:"amount"`
	PaidAmount    int64   `json:"paid_amount"`
	Remaining     int64   `json:"remaining"`
	DueDate       *string `json:"due_date"`
	RepeatMonthly bool    `json:"repeat_monthly"`
	Note          string  `json:"note"`
	Paid          bool    `json:"paid"`
	Overdue       bool    `json:"overdue"`
}

func (app *App) loadBills(ctx context.Context, aid int64, today time.Time) ([]bill, error) {
	rows, err := app.DB.Query(ctx, `SELECT id, name, kind, amount, paid_amount, due_date, repeat_monthly, note
		FROM bills WHERE account_id=$1 ORDER BY (paid_amount >= amount), due_date NULLS LAST, id`, aid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []bill{}
	for rows.Next() {
		var b bill
		var due *time.Time
		if err := rows.Scan(&b.ID, &b.Name, &b.Kind, &b.Amount, &b.PaidAmount, &due, &b.RepeatMonthly, &b.Note); err != nil {
			return nil, err
		}
		b.Remaining = max(b.Amount-b.PaidAmount, 0)
		b.Paid = b.Remaining == 0
		b.DueDate = fmtDatePtr(due)
		b.Overdue = !b.Paid && due != nil && due.Before(today)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (app *App) handleListBills(w http.ResponseWriter, r *http.Request) {
	aid, ok := app.requireAccount(w, r)
	if !ok {
		return
	}
	list, err := app.loadBills(r.Context(), aid, householdToday(r.Context(), app, aid, nowFn()))
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type billInput struct {
	Name          *string `json:"name"`
	Kind          *string `json:"kind"`
	Amount        *int64  `json:"amount"`
	DueDate       *string `json:"due_date"` // "" clears it
	RepeatMonthly *bool   `json:"repeat_monthly"`
	Note          *string `json:"note"`
}

type billState struct {
	name, kind, note string
	amount           int64
	due              *time.Time
	dueDay           *int
	repeat           bool
}

// apply merges the fields present in the request into s and validates it.
func (in billInput) apply(s *billState) error {
	if in.Name != nil {
		s.name = strings.TrimSpace(*in.Name)
	}
	if in.Kind != nil {
		s.kind = *in.Kind
	}
	if in.Amount != nil {
		s.amount = *in.Amount
	}
	if in.Note != nil {
		s.note = strings.TrimSpace(*in.Note)
	}
	if in.RepeatMonthly != nil {
		s.repeat = *in.RepeatMonthly
	}
	if in.DueDate != nil {
		d, err := parseDatePtr(in.DueDate)
		if err != nil {
			return errors.New("invalid due_date (want YYYY-MM-DD)")
		}
		// resending the same date must not turn "the 31st" into the 28th
		if d == nil || s.due == nil || !d.Equal(*s.due) {
			s.due, s.dueDay = d, nil
			if d != nil {
				day := d.Day()
				s.dueDay = &day
			}
		}
	}
	switch {
	case s.name == "" || len(s.name) > 200:
		return errors.New("name is required (up to 200 characters)")
	case s.kind != "bill" && s.kind != "debt" && s.kind != "loan":
		return errors.New("kind must be bill, debt or loan")
	case s.amount <= 0:
		return errors.New("amount must be positive")
	case len(s.note) > 1000:
		return errors.New("note is too long")
	case s.repeat && s.due == nil:
		return errors.New("a monthly bill needs a due_date")
	}
	return nil
}

func (app *App) handleAddBill(w http.ResponseWriter, r *http.Request) {
	aid, ok := app.requireAccount(w, r)
	if !ok {
		return
	}
	var in billInput
	if err := decodeJSON(r, &in); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid json")
		return
	}
	s := billState{kind: "bill"}
	if err := in.apply(&s); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	var id int64
	if err := app.DB.QueryRow(r.Context(),
		"INSERT INTO bills (account_id, name, kind, amount, due_date, due_day, repeat_monthly, note) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id",
		aid, s.name, s.kind, s.amount, s.due, s.dueDay, s.repeat, s.note).Scan(&id); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (app *App) handleUpdateBill(w http.ResponseWriter, r *http.Request) {
	aid, ok := app.requireAccount(w, r)
	if !ok {
		return
	}
	id, err := urlInt64(r, "id")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in billInput
	if err := decodeJSON(r, &in); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid json")
		return
	}
	ctx := r.Context()
	var s billState
	err = app.DB.QueryRow(ctx, "SELECT name, kind, note, amount, due_date, due_day, repeat_monthly FROM bills WHERE id=$1 AND account_id=$2", id, aid).
		Scan(&s.name, &s.kind, &s.note, &s.amount, &s.due, &s.dueDay, &s.repeat)
	if err != nil {
		jsonError(w, http.StatusNotFound, "not found")
		return
	}
	if err := in.apply(&s); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := app.DB.Exec(ctx,
		"UPDATE bills SET name=$1, kind=$2, amount=$3, due_date=$4, due_day=$5, repeat_monthly=$6, note=$7 WHERE id=$8 AND account_id=$9",
		s.name, s.kind, s.amount, s.due, s.dueDay, s.repeat, s.note, id, aid); err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (app *App) handleDeleteBill(w http.ResponseWriter, r *http.Request) {
	aid, ok := app.requireAccount(w, r)
	if !ok {
		return
	}
	id, err := urlInt64(r, "id")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "invalid id")
		return
	}
	tag, err := app.DB.Exec(r.Context(), "DELETE FROM bills WHERE id=$1 AND account_id=$2", id, aid)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		jsonError(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (app *App) handleListBillPayments(w http.ResponseWriter, r *http.Request) {
	aid, ok := app.requireAccount(w, r)
	if !ok {
		return
	}
	id, err := urlInt64(r, "id")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var raw []byte
	err = app.DB.QueryRow(r.Context(), `SELECT COALESCE(json_agg(x), '[]'::json) FROM (
		SELECT p.id, p.amount, p.paid_on, p.member_id, COALESCE(m.display_name,'') AS member_name
		FROM bill_payments p LEFT JOIN members m ON m.id=p.member_id
		WHERE p.bill_id=$1 AND p.account_id=$2 ORDER BY p.id DESC LIMIT 200) x`, id, aid).Scan(&raw)
	if err != nil {
		dbError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

// POST /api/bills/{id}/payments {amount?, currency?, paid_on?}; no amount pays
// what is left. Settling a monthly bill moves it to next month.
func (app *App) handlePayBill(w http.ResponseWriter, r *http.Request) {
	aid, ok := app.requireAccount(w, r)
	if !ok {
		return
	}
	id, err := urlInt64(r, "id")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in struct {
		Amount *int64 `json:"amount"`
		PaidOn string `json:"paid_on"`
	}
	if err := decodeJSON(r, &in); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid json")
		return
	}
	ctx := r.Context()
	paidOn := in.PaidOn
	if paidOn == "" {
		paidOn = householdToday(ctx, app, aid, nowFn()).Format("2006-01-02")
	}
	if !validDate(paidOn) {
		jsonError(w, http.StatusBadRequest, "invalid paid_on (want YYYY-MM-DD)")
		return
	}
	tx, err := app.DB.Begin(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var amount, paid int64
	var due *time.Time
	var dueDay *int
	var repeat bool
	err = tx.QueryRow(ctx, "SELECT amount, paid_amount, due_date, due_day, repeat_monthly FROM bills WHERE id=$1 AND account_id=$2 FOR UPDATE", id, aid).
		Scan(&amount, &paid, &due, &dueDay, &repeat)
	if errors.Is(err, pgx.ErrNoRows) {
		jsonError(w, http.StatusNotFound, "not found")
		return
	} else if err != nil {
		dbError(w, err)
		return
	}
	left := amount - paid
	pay := left
	if in.Amount != nil {
		pay = *in.Amount
	}
	if left <= 0 {
		jsonError(w, http.StatusConflict, "already paid")
		return
	}
	if pay <= 0 || pay > left {
		jsonError(w, http.StatusBadRequest, "amount must be positive and no more than what is left")
		return
	}
	newPaid, newDue := paid+pay, due
	if newPaid >= amount && repeat && due != nil {
		day := due.Day()
		if dueDay != nil {
			day = *dueDay
		}
		next := clampDay(due.Year(), due.Month()+1, day)
		newPaid, newDue = 0, &next
	}
	var pid int64
	err = tx.QueryRow(ctx,
		"INSERT INTO bill_payments (account_id, bill_id, member_id, amount, paid_on, prev_paid_amount, prev_due_date) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id",
		aid, id, currentMemberIDPtr(r), pay, paidOn, paid, due).Scan(&pid)
	if err == nil {
		_, err = tx.Exec(ctx, "UPDATE bills SET paid_amount=$1, due_date=$2 WHERE id=$3", newPaid, newDue, id)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": pid})
}

// Only the latest payment can be undone, so the stored "before" state stays true.
func (app *App) handleUndoBillPayment(w http.ResponseWriter, r *http.Request) {
	aid, ok := app.requireAccount(w, r)
	if !ok {
		return
	}
	id, err1 := urlInt64(r, "id")
	pid, err2 := urlInt64(r, "pid")
	if err1 != nil || err2 != nil {
		jsonError(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	tx, err := app.DB.Begin(ctx)
	if err != nil {
		dbError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var one int
	if err := tx.QueryRow(ctx, "SELECT 1 FROM bills WHERE id=$1 AND account_id=$2 FOR UPDATE", id, aid).Scan(&one); err != nil {
		jsonError(w, http.StatusNotFound, "not found")
		return
	}
	var latest, prevPaid int64
	var prevDue *time.Time
	if err := tx.QueryRow(ctx, "SELECT id, prev_paid_amount, prev_due_date FROM bill_payments WHERE bill_id=$1 ORDER BY id DESC LIMIT 1", id).
		Scan(&latest, &prevPaid, &prevDue); err != nil {
		jsonError(w, http.StatusNotFound, "not found")
		return
	}
	if latest != pid {
		jsonError(w, http.StatusConflict, "only the latest payment can be undone")
		return
	}
	_, err = tx.Exec(ctx, "UPDATE bills SET paid_amount=$1, due_date=$2 WHERE id=$3", prevPaid, prevDue, id)
	if err == nil {
		_, err = tx.Exec(ctx, "DELETE FROM bill_payments WHERE id=$1", pid)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// todayBillsProvider lists what is overdue or due within a week. Also feeds the
// morning digest and the bots' /today. Not shown to kids.
func todayBillsProvider(ctx context.Context, app *App, aid int64, m memberInfo, day time.Time) (*TodaySection, error) {
	if m.Role == roleKid {
		return nil, nil
	}
	list, err := app.loadBills(ctx, aid, day)
	if err != nil {
		return nil, err
	}
	var currency string
	_ = app.DB.QueryRow(ctx, "SELECT COALESCE(currency,'IDR') FROM users WHERE id=$1", aid).Scan(&currency)
	rates := app.ratesFor(ctx, aid)
	until := day.AddDate(0, 0, 7).Format("2006-01-02")
	sec := &TodaySection{Key: "bills", Title: "Bills and debts", Items: []TodayItem{}}
	for _, b := range list {
		if b.Paid || b.DueDate == nil || *b.DueDate > until {
			continue
		}
		detail := formatAlertAmount(b.Remaining, currency, rates) + " due " + *b.DueDate
		if b.Kind == "loan" {
			detail = formatAlertAmount(b.Remaining, currency, rates) + " owed to you by " + *b.DueDate
		}
		sec.Items = append(sec.Items, TodayItem{Kind: "bill", ID: b.ID, Title: b.Name, Detail: detail, Due: *b.DueDate, Overdue: b.Overdue, Link: "/bills"})
		if len(sec.Items) >= 8 {
			break
		}
	}
	return sec, nil
}

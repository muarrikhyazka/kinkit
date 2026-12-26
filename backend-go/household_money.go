package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"
)

// Money is stored as whole IDR. A household that displays another currency has
// one pinned rate (users.fx_rate, units of its currency per 1 IDR) used both to
// convert what it types and to display it, so a figure reads back exactly.

// householdRate returns the household's currency and pinned rate, pinning the
// current one on first use. rate is 0 when no rate has ever been available.
func (app *App) householdRate(ctx context.Context, aid int64) (string, float64) {
	code, pinned := "IDR", 0.0
	_ = app.DB.QueryRow(ctx, "SELECT COALESCE(NULLIF(currency,''),'IDR'), COALESCE(fx_rate,0) FROM users WHERE id=$1", aid).
		Scan(&code, &pinned)
	if code == "IDR" {
		return code, 1
	}
	if pinned > 0 {
		return code, pinned
	}
	live := liveRate(code)
	if live > 0 {
		_, _ = app.DB.Exec(ctx, "UPDATE users SET fx_rate=$1 WHERE id=$2 AND currency=$3 AND fx_rate IS NULL", live, aid, code)
	}
	return code, live
}

func liveRate(code string) float64 {
	if code == "IDR" {
		return 1
	}
	if fc := fxRatesFn(); fc != nil {
		return fc.Rates[code]
	}
	return 0
}

// ratesFor is the live rate table with the household's own currency pinned.
func (app *App) ratesFor(ctx context.Context, aid int64) map[string]float64 {
	code, rate := app.householdRate(ctx, aid)
	out := map[string]float64{}
	if c := loadFxCacheFile(fxCachePath()); c != nil {
		maps.Copy(out, c.Rates)
	}
	if rate > 0 {
		out[code] = rate
	}
	return out
}

// resolveMoney is resolveEntryMoney using the household's pinned rate for its
// own currency; other foreign currencies use the live rate.
func (app *App) resolveMoney(ctx context.Context, aid int64, amount float64, currency string) (int64, *string, *float64, *float64, error) {
	want := strings.ToUpper(strings.TrimSpace(currency))
	if code, rate := app.householdRate(ctx, aid); want == code && code != "IDR" && rate > 0 {
		return resolveEntryMoneyRates(amount, want, map[string]float64{code: rate})
	}
	return resolveEntryMoney(amount, currency)
}

func (app *App) resolvePositiveMoney(ctx context.Context, aid int64, amount float64, currency string) (int64, *string, *float64, *float64, error) {
	idr, cur, orig, rate, err := app.resolveMoney(ctx, aid, amount, currency)
	if err == nil && idr <= 0 {
		err = errAmountNotPositive
	}
	return idr, cur, orig, rate, err
}

// moneyIn converts the named top-level fields of a JSON body from the body's
// "currency" to IDR before the handler runs. Without "currency" (older clients)
// the figures are already IDR and the body is left untouched.
func (app *App) moneyIn(next http.HandlerFunc, fields ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		aid, ok := currentAccountID(r)
		if !ok {
			next(w, r)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			jsonError(w, http.StatusRequestEntityTooLarge, "request too large")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		var body map[string]any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&body) != nil {
			next(w, r) // the handler reports bad JSON
			return
		}
		currency, _ := body["currency"].(string)
		currency = strings.ToUpper(strings.TrimSpace(currency))
		if currency == "" || currency == "IDR" {
			next(w, r)
			return
		}
		delete(body, "currency")
		for _, f := range fields {
			n, ok := body[f].(json.Number)
			if !ok {
				continue
			}
			v, err := n.Float64()
			if err != nil {
				continue
			}
			idr, err := app.toIDR(r.Context(), aid, v, currency)
			if err != nil {
				writeMoneyError(w, err)
				return
			}
			body[f] = idr
		}
		out, err := json.Marshal(body)
		if err != nil {
			jsonError(w, http.StatusBadRequest, "invalid json")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(out))
		next(w, r)
	}
}

// toIDR converts any sign (including zero) of amount into whole IDR.
func (app *App) toIDR(ctx context.Context, aid int64, amount float64, currency string) (int64, error) {
	if code, rate := app.householdRate(ctx, aid); currency == code && rate > 0 {
		return convertToIDR(amount, currency, map[string]float64{code: rate})
	}
	var rates map[string]float64
	if fc := fxRatesFn(); fc != nil {
		rates = fc.Rates
	}
	return convertToIDR(amount, currency, rates)
}

// nowFn is overridden by tests.
var nowFn = time.Now

// localNow is the household's wall-clock time expressed in UTC, for picking the
// calendar day or month. Don't compare it with stored instants.
func (app *App) localNow(ctx context.Context, aid int64) time.Time {
	return wallClock(nowFn(), householdLocation(ctx, app, aid))
}

func wallClock(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

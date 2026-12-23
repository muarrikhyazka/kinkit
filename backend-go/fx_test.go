package main

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// usdRates: 1 IDR = 0.0000625 USD, so 1 USD = 16000 IDR.
var usdRates = map[string]float64{"USD": 0.0000625}

func stubFxRates(t *testing.T, fc *fxCache) {
	t.Helper()
	prev := fxRatesFn
	fxRatesFn = func() *fxCache { return fc }
	t.Cleanup(func() { fxRatesFn = prev })
}

func TestConvertToIDR(t *testing.T) {
	cases := []struct {
		name     string
		amount   float64
		currency string
		rates    map[string]float64
		want     int64
		wantErr  error
	}{
		{"IDR rounds", 125000.4, "IDR", nil, 125000, nil},
		{"empty currency is IDR", 25000, "", nil, 25000, nil},
		{"lower case code", 10.5, "usd", usdRates, 168000, nil},
		{"USD via rate", 10.5, "USD", usdRates, 168000, nil},
		{"unknown code", 10, "XYZ", usdRates, 0, errUnsupportedCurrency},
		{"missing rate", 10, "USD", map[string]float64{}, 0, errNoExchangeRate},
		{"zero rate", 10, "USD", map[string]float64{"USD": 0}, 0, errNoExchangeRate},
		{"nil rates", 10, "USD", nil, 0, errNoExchangeRate},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := convertToIDR(c.amount, c.currency, c.rates)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if got != c.want {
				t.Fatalf("got %d, want %d", got, c.want)
			}
		})
	}
}

func TestResolveEntryMoney(t *testing.T) {
	stubFxRates(t, &fxCache{Base: "IDR", Rates: usdRates})

	idr, cur, orig, rate, err := resolveEntryMoney(25000, "")
	if err != nil || idr != 25000 || cur != nil || orig != nil || rate != nil {
		t.Fatalf("IDR: idr=%d cur=%v orig=%v rate=%v err=%v", idr, cur, orig, rate, err)
	}

	idr, cur, orig, rate, err = resolveEntryMoney(10.5, "USD")
	if err != nil || idr != 168000 || cur == nil || *cur != "USD" || orig == nil || *orig != 10.5 || rate == nil || *rate != 0.0000625 {
		t.Fatalf("USD: idr=%d err=%v", idr, err)
	}

	if _, _, _, _, err := resolveEntryMoney(10, "XYZ"); !errors.Is(err, errUnsupportedCurrency) {
		t.Fatalf("unknown code: %v", err)
	}
	if _, _, _, _, err := resolveEntryMoney(0, "USD"); !errors.Is(err, errAmountNotPositive) {
		t.Fatalf("zero foreign amount: %v", err)
	}

	stubFxRates(t, nil)
	if _, _, _, _, err := resolveEntryMoney(10, "USD"); !errors.Is(err, errNoExchangeRate) {
		t.Fatalf("no cache: %v", err)
	}
	// IDR never asks for a rate
	if _, _, _, _, err := resolveEntryMoney(10000, "IDR"); err != nil {
		t.Fatalf("IDR without rates: %v", err)
	}
}

func TestIncomeAndRecurringForeignCurrency(t *testing.T) {
	app, srv := newTestServer(t)
	c := newClient(t, srv)
	_, aid := c.signup()
	stubFxRates(t, &fxCache{Base: "IDR", Rates: map[string]float64{"USD": 0.0000625, "EUR": 0.00005}})

	// income: create in EUR, then PATCH only the currency (typed amount kept)
	var inc map[string]any
	if code := c.do("POST", "/api/income", map[string]any{"tx_date": "2026-03-05", "description": "Freelance", "amount": 100, "currency": "EUR"}, &inc); code != 200 {
		t.Fatalf("add income: %d %v", code, inc)
	}
	incPath := fmt.Sprintf("/api/income/%d", int64(inc["id"].(float64)))
	if code := c.do("PATCH", incPath, map[string]any{"currency": "USD"}, nil); code != 200 {
		t.Fatalf("patch income currency: %d", code)
	}
	var amt int64
	var cur *string
	if err := app.DB.QueryRow(context.Background(), "SELECT amount, currency FROM income_entries WHERE account_id=$1 AND description='Freelance'", aid).Scan(&amt, &cur); err != nil {
		t.Fatal(err)
	}
	if amt != 1600000 || cur == nil || *cur != "USD" {
		t.Fatalf("income after currency patch: amount=%d currency=%v", amt, cur)
	}
	if code := c.do("PATCH", incPath, map[string]any{"amount": 50000}, nil); code != 200 {
		t.Fatalf("patch income amount: %d", code)
	}
	if err := app.DB.QueryRow(context.Background(), "SELECT amount, currency FROM income_entries WHERE account_id=$1 AND description='Freelance'", aid).Scan(&amt, &cur); err != nil {
		t.Fatal(err)
	}
	if amt != 50000 || cur != nil {
		t.Fatalf("IDR amount edit should clear currency: amount=%d currency=%v", amt, cur)
	}

	// recurring: monthly USD rule, then the worker re-converts at the current rate
	today := time.Now().UTC()
	var rule map[string]any
	if code := c.do("POST", "/api/recurring", map[string]any{
		"description": "Streaming", "amount": 10.5, "currency": "USD", "frequency": "monthly",
		"start_date": today.Format("2006-01-02"),
	}, &rule); code != 200 {
		t.Fatalf("add recurring: %d %v", code, rule)
	}
	stubFxRates(t, &fxCache{Base: "IDR", Rates: map[string]float64{"USD": 0.00005}}) // 1 USD = 20000 IDR
	next := today.AddDate(0, 1, 0)
	if _, err := app.generateRecurring(context.Background(), aid, 0, next); err != nil {
		t.Fatal(err)
	}
	var sAmt int64
	var sRate *float64
	if err := app.DB.QueryRow(context.Background(),
		"SELECT amount, fx_rate::float8 FROM spending WHERE account_id=$1 AND source='recurring' AND tx_date=$2",
		aid, next.Format("2006-01-02")).Scan(&sAmt, &sRate); err != nil {
		t.Fatal(err)
	}
	if sAmt != 210000 || sRate == nil || *sRate != 0.00005 {
		t.Fatalf("worker should re-convert at current rate: amount=%d rate=%v", sAmt, sRate)
	}

	// no rate: the worker falls back to the rule's stored IDR amount
	stubFxRates(t, nil)
	later := today.AddDate(0, 2, 0)
	if _, err := app.generateRecurring(context.Background(), aid, 0, later); err != nil {
		t.Fatal(err)
	}
	if err := app.DB.QueryRow(context.Background(),
		"SELECT amount FROM spending WHERE account_id=$1 AND source='recurring' AND tx_date=$2",
		aid, later.Format("2006-01-02")).Scan(&sAmt); err != nil {
		t.Fatal(err)
	}
	if sAmt != 168000 {
		t.Fatalf("no-rate fallback: amount=%d want 168000", sAmt)
	}
}

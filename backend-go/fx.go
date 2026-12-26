package main

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"time"
)

// fx rates (12h file cache, no new deps)

const fxCacheTTL = 12 * time.Hour
const fxAPIURL = "https://open.er-api.com/v6/latest/IDR"

type fxCache struct {
	Base      string             `json:"base"`
	Rates     map[string]float64 `json:"rates"`
	FetchedAt *float64           `json:"fetched_at"`
}

func fxCachePath() string {
	return getenv("FX_CACHE_PATH", "/app/data/fx_rates.json")
}

func loadFxCacheFile(path string) *fxCache {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var c fxCache
	if err := json.Unmarshal(b, &c); err != nil {
		return nil
	}
	return &c
}

func saveFxCacheFile(path string, c *fxCache) {
	_ = os.MkdirAll(dirOf(path), 0o755)
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, b, 0o644)
}

func dirOf(path string) string {
	i := strings.LastIndex(path, "/")
	if i < 0 {
		return "."
	}
	return path[:i]
}

// getFxRates ports get_fx_rates(): file-cached rates, refreshed at most once
// per 12h via stdlib net/http, stale cache (or nil) beats a hard failure.
func getFxRates() *fxCache {
	path := fxCachePath()
	cached := loadFxCacheFile(path)
	now := float64(time.Now().UTC().Unix())
	if cached != nil && cached.FetchedAt != nil && now-*cached.FetchedAt < fxCacheTTL.Seconds() {
		return cached
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(fxAPIURL)
	if err != nil {
		return cached
	}
	defer resp.Body.Close()
	var data struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil || resp.StatusCode != http.StatusOK || len(data.Rates) == 0 {
		return cached
	}
	fetchedAt := now
	fresh := &fxCache{Base: "IDR", Rates: data.Rates, FetchedAt: &fetchedAt}
	saveFxCacheFile(path, fresh)
	return fresh
}

func (app *App) handleFxRates(w http.ResponseWriter, r *http.Request) {
	cached := getFxRates()
	if cached == nil {
		writeJSON(w, http.StatusOK, map[string]any{"base": "IDR", "rates": map[string]float64{"IDR": 1}, "fetched_at": nil})
		return
	}
	writeJSON(w, http.StatusOK, cached)
}

// fxRatesFn is the rate source for entries typed in a foreign currency. Tests
// override it so they never touch the network.
var fxRatesFn = getFxRates

var (
	errUnsupportedCurrency = errors.New("unsupported currency")
	errNoExchangeRate      = errors.New("exchange rate unavailable")
	errAmountNotPositive   = errors.New("amount must be positive")
)

// convertToIDR turns amount (in currency) into whole IDR. rates[X] is units of
// X per 1 IDR, so IDR = amount / rates[X]. An empty currency or IDR rounds the
// amount as is.
func convertToIDR(amount float64, currency string, rates map[string]float64) (int64, error) {
	code := strings.ToUpper(strings.TrimSpace(currency))
	if code == "" || code == "IDR" {
		return int64(math.Round(amount)), nil
	}
	if _, ok := currencies[code]; !ok {
		return 0, errUnsupportedCurrency
	}
	rate := rates[code]
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 0, errNoExchangeRate
	}
	return int64(math.Round(amount / rate)), nil
}

// resolveEntryMoney converts a request amount typed in currency into the IDR
// amount to store. For a foreign currency it also returns the code, the typed
// amount and the rate used; for IDR those are nil, so the row keeps NULLs.
func resolveEntryMoney(amount float64, currency string) (idr int64, cur *string, orig *float64, rate *float64, err error) {
	var rates map[string]float64
	if code := strings.ToUpper(strings.TrimSpace(currency)); code != "" && code != "IDR" && amount > 0 {
		if fc := fxRatesFn(); fc != nil {
			rates = fc.Rates
		}
	}
	return resolveEntryMoneyRates(amount, currency, rates)
}

func resolveEntryMoneyRates(amount float64, currency string, rates map[string]float64) (idr int64, cur *string, orig *float64, rate *float64, err error) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, nil, nil, nil, errAmountNotPositive
	}
	code := strings.ToUpper(strings.TrimSpace(currency))
	if code == "" || code == "IDR" {
		// IDR keeps the pre-existing rules: callers validate the sign themselves.
		idr, err = convertToIDR(amount, "", nil)
		return idr, nil, nil, nil, err
	}
	if amount <= 0 {
		return 0, nil, nil, nil, errAmountNotPositive
	}
	idr, err = convertToIDR(amount, code, rates)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	if idr <= 0 {
		return 0, nil, nil, nil, errAmountNotPositive
	}
	r := rates[code]
	return idr, &code, &amount, &r, nil
}

// writeMoneyError maps resolveEntryMoney / convertToIDR errors to HTTP replies.
func writeMoneyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errUnsupportedCurrency):
		jsonError(w, http.StatusBadRequest, "unsupported currency")
	case errors.Is(err, errNoExchangeRate):
		jsonError(w, http.StatusServiceUnavailable, "exchange rate unavailable, try again later")
	default:
		jsonError(w, http.StatusBadRequest, err.Error())
	}
}

package main

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func dbScalar[T any](t *testing.T, app *App, q string, args ...any) (v T) {
	t.Helper()
	if err := app.DB.QueryRow(context.Background(), q, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return v
}

// joinMember creates a member of owner's household and logs a client in as them.
func joinMember(t *testing.T, srv *httptest.Server, owner *testClient, role string) (*testClient, string) {
	t.Helper()
	email := uniqueEmail()
	if code := owner.do("POST", "/api/family/members", map[string]any{"email": email, "password": "temp-pass-123", "role": role}, nil); code != 200 {
		t.Fatalf("add %s: %d", role, code)
	}
	c := newClient(t, srv)
	loginAs(t, c, email, "temp-pass-123")
	return c, email
}

func TestPasswordChangeAndDisableRevokeSessions(t *testing.T) {
	app, srv := newTestServer(t)
	a := newClient(t, srv)
	email, aid := a.signup()
	b := newClient(t, srv)
	loginAs(t, b, email, "password123")

	if code := a.do("POST", "/api/me/password", map[string]any{"current_password": "password123", "new_password": "password456"}, nil); code != 200 {
		t.Fatalf("change password: %d", code)
	}
	if code := a.do("GET", "/api/family", nil, nil); code != 200 {
		t.Fatalf("changing device signed out: %d", code)
	}
	if code := b.do("GET", "/api/family", nil, nil); code != 401 {
		t.Fatalf("other device still signed in: %d", code)
	}
	if _, err := app.DB.Exec(context.Background(), "UPDATE users SET is_disabled=TRUE WHERE id=$1", aid); err != nil {
		t.Fatal(err)
	}
	if code := a.do("GET", "/api/family", nil, nil); code != 401 {
		t.Fatalf("disabled household still signed in: %d", code)
	}
}

func TestSecretsHiddenFromKidsAndCrossHouseholdIDs(t *testing.T) {
	app, srv := newTestServer(t)
	owner := newClient(t, srv)
	_, aid := owner.signup()
	owner.do("POST", "/api/integrations", map[string]any{"platform": "telegram", "platform_token": "1:abc", "chat_id": "-5"}, nil)
	owner.do("POST", "/api/tv-tokens", map[string]any{"name": "TV"}, nil)
	for _, role := range []string{"kid", "viewer"} {
		c, _ := joinMember(t, srv, owner, role)
		for path, key := range map[string]string{"/api/integrations": "bot_token", "/api/tv-tokens": "token"} {
			var rows []map[string]any
			if code := c.do("GET", path, nil, &rows); code != 200 || len(rows) != 1 || rows[0][key] != "" {
				t.Fatalf("%s as %s: %d %v", path, role, code, rows)
			}
		}
	}

	other := newClient(t, srv)
	_, oid := other.signup()
	cat := dbScalar[int64](t, app, "SELECT id FROM categories WHERE account_id=$1 LIMIT 1", aid)
	if code := other.do("POST", "/api/budgeting/expense", map[string]any{"year": 2026, "month": 1, "category_id": cat, "amount": 5}, nil); code != 400 {
		t.Fatalf("budget with another household's category: %d", code)
	}
	var acc int64
	if err := app.DB.QueryRow(context.Background(), "INSERT INTO accounts (account_id, name) VALUES ($1,'Bank') RETURNING id", aid).Scan(&acc); err != nil {
		t.Fatal(err)
	}
	if code := other.do("POST", "/api/assets", map[string]any{"description": "x", "value": 1, "account_id": acc}, nil); code != 400 {
		t.Fatalf("asset in another household's account: %d", code)
	}
	if n := dbScalar[int](t, app, "SELECT COUNT(*) FROM assets WHERE account_id=$1", oid); n != 0 {
		t.Fatalf("asset stored: %d", n)
	}
}

// fakeSMTP accepts one plain SMTP delivery and returns the message.
func fakeSMTP(t *testing.T) (addr string, got <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	ch := make(chan string, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			rd := bufio.NewReader(c)
			say := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
			say("220 test")
			var msg strings.Builder
			data := false
			for {
				line, err := rd.ReadString('\n')
				if err != nil {
					break
				}
				switch {
				case data && line == ".\r\n":
					data = false
					ch <- msg.String()
					say("250 ok")
				case data:
					msg.WriteString(line)
				case strings.HasPrefix(line, "DATA"):
					data = true
					say("354 go")
				case strings.HasPrefix(line, "QUIT"):
					say("221 bye")
				default:
					say("250 ok")
				}
			}
			c.Close()
		}
	}()
	return l.Addr().String(), ch
}

func TestResetMailAndHashedToken(t *testing.T) {
	app, srv := newTestServer(t)
	c := newClient(t, srv)
	email, _ := c.signup()

	addr, got := fakeSMTP(t)
	host, port, _ := net.SplitHostPort(addr)
	t.Setenv("SMTP_HOST", host)
	t.Setenv("SMTP_PORT", port)
	t.Setenv("SMTP_FROM", "kinkit@example.test")
	if code := newClient(t, srv).do("POST", "/api/password-reset/request", map[string]any{"email": email}, nil); code != 200 {
		t.Fatalf("request: %d", code)
	}
	var msg string
	select {
	case msg = <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("no mail")
	}
	m := regexp.MustCompile(`reset-password\?token=([^\s]+)`).FindStringSubmatch(msg)
	if m == nil || !strings.Contains(msg, "To: "+email) {
		t.Fatalf("mail: %q", msg)
	}
	if n := dbScalar[int](t, app, "SELECT COUNT(*) FROM password_resets WHERE token=$1", m[1]); n != 0 {
		t.Fatal("reset token stored in the clear")
	}
	fresh := newClient(t, srv)
	if code := fresh.do("POST", "/api/password-reset/confirm", map[string]any{"token": m[1], "new_password": "brand-new-pass"}, nil); code != 200 {
		t.Fatalf("confirm: %d", code)
	}
	if code := c.do("GET", "/api/family", nil, nil); code != 401 {
		t.Fatalf("session survived a reset: %d", code)
	}
	if code := fresh.do("POST", "/api/password-reset/confirm", map[string]any{"token": m[1], "new_password": "brand-new-pass"}, nil); code != 400 {
		t.Fatalf("token reuse: %d", code)
	}
}

func TestCSRFGuardAndPrivateHomeserver(t *testing.T) {
	h := csrfGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for _, c := range []struct {
		method, path, site string
		want               int
	}{
		{"POST", "/api/spending", "cross-site", 403},
		{"POST", "/api/spending", "same-site", 403},
		{"POST", "/api/spending", "same-origin", 200},
		{"POST", "/api/spending", "", 200},
		{"GET", "/api/tv/data", "cross-site", 200},
		{"POST", "/api/bot/spending", "cross-site", 200},
	} {
		req := httptest.NewRequest(c.method, c.path, nil)
		if c.site != "" {
			req.Header.Set("Sec-Fetch-Site", c.site)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %s from %q: %d want %d", c.method, c.path, c.site, rec.Code, c.want)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	old := allowPrivateHomeservers
	allowPrivateHomeservers = false
	defer func() { allowPrivateHomeservers = old }()
	if _, err := matrixHTTPClient.Get(srv.URL); err == nil {
		t.Error("loopback homeserver was not blocked")
	}
	for _, ip := range []string{"10.0.0.1", "169.254.169.254", "100.64.0.1", "::1", "::ffff:192.168.1.1"} {
		if publicIP(netip.MustParseAddr(ip)) {
			t.Errorf("%s counted as public", ip)
		}
	}
}

func TestForeignHouseholdMoney(t *testing.T) {
	app, srv := newTestServer(t)
	old := fxRatesFn
	t.Cleanup(func() { fxRatesFn = old })
	usd := 0.0000625 // 1 USD = 16,000 IDR
	fxRatesFn = func() *fxCache { return &fxCache{Base: "IDR", Rates: map[string]float64{"USD": usd, "EUR": 0.00005}} }

	c := newClient(t, srv)
	_, aid := c.signup()
	if code := c.do("PATCH", "/api/me/settings", map[string]any{"currency": "USD"}, nil); code != 200 {
		t.Fatalf("currency: %d", code)
	}
	var me map[string]any
	c.do("GET", "/api/me", nil, &me)
	if me["fx_rate"] != usd {
		t.Fatalf("me.fx_rate: %v", me["fx_rate"])
	}
	usd = 0.00006 // the live rate moves; the household's doesn't

	cat := dbScalar[int64](t, app, "SELECT id FROM categories WHERE account_id=$1 LIMIT 1", aid)
	ok := func(method, path string, body map[string]any, out any) {
		t.Helper()
		if code := c.do(method, path, body, out); code != 200 {
			t.Fatalf("%s %s: %d", method, path, code)
		}
	}
	ok("POST", "/api/budgeting/expense", map[string]any{"year": 2026, "month": 1, "category_id": cat, "amount": 500, "currency": "USD"}, nil)
	ok("POST", "/api/assets", map[string]any{"description": "Cash", "value": 12.5, "currency": "USD"}, nil)
	ok("POST", "/api/goals", map[string]any{"name": "Trip", "target_amount": 1000, "saved_amount": 0, "currency": "USD"}, nil)
	ok("POST", "/api/spending", map[string]any{"tx_date": "2026-01-02", "description": "Lunch", "amount": 10, "currency": "USD"}, nil)
	for q, want := range map[string]int64{
		"SELECT amount FROM budget_expense WHERE account_id=$1":       8_000_000,
		"SELECT value FROM assets WHERE account_id=$1":                200_000,
		"SELECT target_amount FROM savings_goals WHERE account_id=$1": 16_000_000,
		"SELECT amount FROM spending WHERE account_id=$1":             160_000,
	} {
		if got := dbScalar[int64](t, app, q, aid); got != want {
			t.Errorf("%s = %d want %d", q, got, want)
		}
	}
	// without "currency" (older clients) figures are IDR as before
	ok("POST", "/api/assets", map[string]any{"description": "Old", "value": 7000}, nil)
	if got := dbScalar[int64](t, app, "SELECT value FROM assets WHERE account_id=$1 AND description='Old'", aid); got != 7000 {
		t.Errorf("legacy asset = %d", got)
	}

	// resending a foreign entry's own money keeps its IDR amount and rate
	sid := dbScalar[int64](t, app, "SELECT id FROM spending WHERE account_id=$1", aid)
	if _, err := app.DB.Exec(context.Background(), "UPDATE spending SET currency='EUR', original_amount=8, amount=150000 WHERE id=$1", sid); err != nil {
		t.Fatal(err)
	}
	ok("PATCH", "/api/spending/"+itoa(sid), map[string]any{"description": "Dinner", "amount": 8, "currency": "EUR"}, nil)
	if got := dbScalar[int64](t, app, "SELECT amount FROM spending WHERE id=$1", sid); got != 150000 {
		t.Errorf("unchanged foreign entry re-converted: %d", got)
	}
	ok("PATCH", "/api/spending/"+itoa(sid), map[string]any{"amount": 9, "currency": "EUR"}, nil)
	if got := dbScalar[int64](t, app, "SELECT amount FROM spending WHERE id=$1", sid); got != 180000 {
		t.Errorf("changed foreign amount: %d", got)
	}

	// CSV import in the household currency keeps decimals
	var res map[string]any
	if code := c.upload("/api/import/spending", "b.csv", []byte("Date,Description,Amount\n2026-01-03,Coffee,4.75\n"),
		map[string]string{"options": `{"currency":"USD","date_order":"ymd"}`}, &res); code != 200 {
		t.Fatalf("import: %d %v", code, res)
	}
	if got := dbScalar[int64](t, app, "SELECT amount FROM spending WHERE account_id=$1 AND description='Coffee'", aid); got != 76_000 {
		t.Errorf("imported = %d, res %v", got, res)
	}

	// a bot amount without a currency is in the household currency
	c.do("POST", "/api/integrations", map[string]any{"platform": "telegram", "platform_token": "1:abc", "chat_id": "-5"}, nil)
	token := dbScalar[string](t, app, "SELECT bot_token FROM integrations WHERE account_id=$1", aid)
	req, _ := http.NewRequest("POST", srv.URL+"/api/bot/spending", strings.NewReader(`{"tx_date":"2026-01-04","description":"Tea","amount":2.5}`))
	req.Header.Set("X-Bot-Token", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := dbScalar[int64](t, app, "SELECT amount FROM spending WHERE account_id=$1 AND description='Tea'", aid); got != 40_000 {
		t.Errorf("bot amount = %d (status %d)", got, resp.StatusCode)
	}
}

func TestUnlinkedChatBotIsLimited(t *testing.T) {
	app, srv := newTestServer(t)
	c := newClient(t, srv)
	_, aid := c.signup()
	c.do("POST", "/api/integrations", map[string]any{"platform": "telegram", "platform_token": "1:abc"}, nil)
	token := dbScalar[string](t, app, "SELECT bot_token FROM integrations WHERE account_id=$1", aid)
	for path, want := range map[string]int{"/api/bot/config": 200, "/api/bot/spending/recent": 403, "/api/bot/today": 403} {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.Header.Set("X-Bot-Token", token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: %d want %d", path, resp.StatusCode, want)
		}
	}
}

func TestHouseholdDay(t *testing.T) {
	app, srv := newTestServer(t)
	old := nowFn
	t.Cleanup(func() { nowFn = old })
	nowFn = func() time.Time { return time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC) }
	c := newClient(t, srv)
	_, aid := c.signup()
	if code := c.do("PATCH", "/api/settings/timezone", map[string]any{"timezone": "Asia/Jakarta"}, nil); code != 200 {
		if _, err := app.DB.Exec(context.Background(), "UPDATE users SET timezone='Asia/Jakarta' WHERE id=$1", aid); err != nil {
			t.Fatal(err)
		}
	}
	got := app.localNow(context.Background(), aid)
	if got.Format("2006-01-02 15:04") != "2027-01-01 03:00" {
		t.Fatalf("localNow = %v", got)
	}
	var tok map[string]any
	c.do("POST", "/api/tv-tokens", map[string]any{"name": "TV"}, &tok)
	token := dbScalar[string](t, app, "SELECT token FROM tv_tokens WHERE account_id=$1", aid)
	var tv map[string]any
	newClient(t, srv).do("GET", "/api/tv/data?k="+token, nil, &tv)
	if tv["year"] != float64(2027) || tv["month"] != float64(1) {
		t.Fatalf("tv month: %v-%v", tv["year"], tv["month"])
	}
}

func TestDeleteOwnAccount(t *testing.T) {
	app, srv := newTestServer(t)
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	owner := newClient(t, srv)
	_, aid := owner.signup()
	kid, _ := joinMember(t, srv, owner, "kid")
	parent, _ := joinMember(t, srv, owner, "parent")

	cat := dbScalar[int64](t, app, "SELECT id FROM categories WHERE account_id=$1 LIMIT 1", aid)
	owner.do("POST", "/api/spending", map[string]any{"tx_date": "2026-01-02", "description": "Bread", "amount": 100, "category": "Food"}, nil)
	owner.do("POST", "/api/budgeting/expense", map[string]any{"year": 2026, "month": 1, "category_id": cat, "amount": 500}, nil)
	owner.do("POST", "/api/goals", map[string]any{"name": "Trip", "target_amount": 10, "category_id": cat}, nil)
	owner.do("POST", "/api/chores", map[string]any{"title": "Water plants", "schedule": "daily"}, nil)
	owner.do("POST", "/api/lists", map[string]any{"name": "Groceries", "kind": "shopping"}, nil)
	owner.do("POST", "/api/reminders", map[string]any{"title": "Meds", "kind": "daily", "time": "08:00"}, nil)
	owner.do("POST", "/api/integrations", map[string]any{"platform": "telegram", "platform_token": "1:abc", "chat_id": "-5"}, nil)
	receipts := filepath.Join(dir, "receipts", itoa(aid))
	if err := os.MkdirAll(receipts, 0o750); err != nil {
		t.Fatal(err)
	}

	if code := kid.do("DELETE", "/api/me", map[string]any{"password": "nope"}, nil); code != 400 {
		t.Fatalf("wrong password: %d", code)
	}
	var res map[string]any
	if code := kid.do("DELETE", "/api/me", map[string]any{"password": "temp-pass-123"}, &res); code != 200 || res["deleted"] != "member" {
		t.Fatalf("kid delete: %d %v", code, res)
	}
	if n := dbScalar[int](t, app, "SELECT COUNT(*) FROM members WHERE account_id=$1", aid); n != 2 {
		t.Fatalf("members = %d", n)
	}
	if code := owner.do("DELETE", "/api/me", map[string]any{"password": "password123"}, &res); code != 200 || res["deleted"] != "household" {
		t.Fatalf("owner delete: %d %v", code, res)
	}
	for _, q := range []string{"SELECT COUNT(*) FROM users WHERE id=$1", "SELECT COUNT(*) FROM members WHERE account_id=$1", "SELECT COUNT(*) FROM spending WHERE account_id=$1"} {
		if n := dbScalar[int](t, app, q, aid); n != 0 {
			t.Errorf("%s = %d", q, n)
		}
	}
	if _, err := os.Stat(receipts); !os.IsNotExist(err) {
		t.Errorf("uploads left behind: %v", err)
	}
	if code := parent.do("GET", "/api/family", nil, nil); code != 401 {
		t.Errorf("parent session after household deletion: %d", code)
	}
}

func TestCategoryRenameTrendClampAndConcurrentPoints(t *testing.T) {
	app, srv := newTestServer(t)
	c := newClient(t, srv)
	_, aid := c.signup()
	cat := dbScalar[int64](t, app, "SELECT id FROM categories WHERE account_id=$1 AND name='Food'", aid)
	c.do("POST", "/api/spending", map[string]any{"tx_date": "2026-01-02", "description": "Bread", "amount": 100, "category": "Food"}, nil)
	if code := c.do("PATCH", "/api/categories/"+itoa(cat), map[string]any{"name": "Meals"}, nil); code != 200 {
		t.Fatalf("rename: %d", code)
	}
	if n := dbScalar[int](t, app, "SELECT COUNT(*) FROM spending WHERE account_id=$1 AND category_name='Meals'", aid); n != 1 {
		t.Errorf("renamed rows = %d", n)
	}
	var trend []any
	if code := c.do("GET", "/api/trend?count=100000", nil, &trend); code != 200 || len(trend) > 60 {
		t.Errorf("trend: %d, %d rows", code, len(trend))
	}
	if code := c.do("POST", "/api/spending", map[string]any{"description": "No date", "amount": 1}, nil); code != 200 {
		t.Errorf("missing tx_date: %d", code)
	}
	if code := c.do("POST", "/api/spending", map[string]any{"tx_date": "soon", "amount": 1}, nil); code != 400 {
		t.Errorf("bad tx_date: %d", code)
	}

	other := newClient(t, srv)
	_, oid := other.signup()
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			app.awardPointsForLog(context.Background(), oid)
		}()
	}
	wg.Wait()
	want := int64(pointsPerLog + streakBonusPerDay)
	if got := dbScalar[int64](t, app, "SELECT points FROM user_points WHERE account_id=$1", oid); got != want {
		t.Errorf("points = %d want %d", got, want)
	}
}

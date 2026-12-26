package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"testing"
	"time"
)

func TestTOTPVector(t *testing.T) {
	// RFC 6238 appendix B, SHA-1, T=59 (last six digits)
	if got := totpCode([]byte("12345678901234567890"), 59/30); got != "287082" {
		t.Fatalf("totp = %s", got)
	}
}

func currentCode(t *testing.T, secret string, offset int64) string {
	t.Helper()
	key, err := b32.DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return totpCode(key, time.Now().Unix()/30+offset)
}

func TestTwoFactorSignIn(t *testing.T) {
	_, srv := newTestServer(t)
	a := newClient(t, srv)
	email, _ := a.signup()
	other := newClient(t, srv)
	loginAs(t, other, email, "password123")

	if code := a.do("POST", "/api/me/2fa/setup", map[string]any{"password": "nope"}, nil); code != 400 {
		t.Fatalf("setup with wrong password: %d", code)
	}
	var setup map[string]any
	if code := a.do("POST", "/api/me/2fa/setup", map[string]any{"password": "password123"}, &setup); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	secret := setup["secret"].(string)
	var enabled struct {
		Codes []string `json:"recovery_codes"`
	}
	if code := a.do("POST", "/api/me/2fa/enable", map[string]any{"code": currentCode(t, secret, -1)}, &enabled); code != 200 || len(enabled.Codes) != 10 {
		t.Fatalf("enable: %d %v", code, enabled)
	}
	if code := other.do("GET", "/api/family", nil, nil); code != 401 {
		t.Fatalf("other session survived enabling 2FA: %d", code)
	}
	login := func(extra string) (int, map[string]any) {
		rateLimitMu.Lock()
		clear(rateLimitHits)
		rateLimitMu.Unlock()
		var res map[string]any
		code := newClient(t, srv).do("POST", "/api/login", map[string]any{"email": email, "password": "password123", "code": extra}, &res)
		return code, res
	}
	if code, res := login(""); code != 401 || res["two_factor_required"] != true {
		t.Fatalf("login without code: %d %v", code, res)
	}
	now := currentCode(t, secret, 0)
	if code, res := login(now); code != 200 {
		t.Fatalf("login with code: %d %v", code, res)
	}
	if code, _ := login(now); code != 401 {
		t.Fatalf("replayed code accepted: %d", code)
	}
	if code, res := login(enabled.Codes[0]); code != 200 {
		t.Fatalf("recovery code: %d %v", code, res)
	}
	if code, _ := login(enabled.Codes[0]); code != 401 {
		t.Fatalf("recovery code reused: %d", code)
	}
	if code := a.do("POST", "/api/me/2fa/disable", map[string]any{"password": "password123", "code": enabled.Codes[1]}, nil); code != 200 {
		t.Fatalf("disable: %d", code)
	}
}

func TestBills(t *testing.T) {
	_, srv := newTestServer(t)
	a := newClient(t, srv)
	a.signup()
	var made map[string]any
	if code := a.do("POST", "/api/bills", map[string]any{"name": "Rent", "amount": 1000, "due_date": "2026-01-31", "repeat_monthly": true}, &made); code != 200 {
		t.Fatalf("add: %d %v", code, made)
	}
	base := "/api/bills/" + jsonID(made["id"])
	list := func() bill {
		var l []bill
		a.do("GET", "/api/bills", nil, &l)
		return l[0]
	}
	if code := a.do("POST", base+"/payments", map[string]any{"amount": 400}, nil); code != 200 {
		t.Fatalf("part payment: %d", code)
	}
	if b := list(); b.Remaining != 600 || *b.DueDate != "2026-01-31" || !b.Overdue {
		t.Fatalf("after part payment: %+v", b)
	}
	if code := a.do("POST", base+"/payments", map[string]any{"amount": 601}, nil); code != 400 {
		t.Fatalf("overpay: %d", code)
	}
	var rest map[string]any
	a.do("POST", base+"/payments", map[string]any{}, &rest)
	if b := list(); b.Remaining != 1000 || *b.DueDate != "2026-02-28" {
		t.Fatalf("after settling: %+v", b)
	}
	a.do("POST", base+"/payments", map[string]any{}, nil)
	if b := list(); *b.DueDate != "2026-03-31" {
		t.Fatalf("lost the 31st: %+v", b)
	}
	if code := a.do("DELETE", base+"/payments/"+jsonID(rest["id"]), nil, nil); code != 409 {
		t.Fatalf("undo of an old payment: %d", code)
	}
	var today map[string]any
	a.do("GET", "/api/today", nil, &today)
	if raw, _ := json.Marshal(today); !bytes.Contains(raw, []byte(`"Rent"`)) {
		t.Fatalf("bill missing from today: %s", raw)
	}

	kid, _ := joinMember(t, srv, a, "kid")
	if code := kid.do("POST", base+"/payments", map[string]any{}, nil); code != 403 {
		t.Fatalf("kid paid: %d", code)
	}
	stranger := newClient(t, srv)
	stranger.signup()
	for _, m := range []string{"PATCH", "DELETE"} {
		if code := stranger.do(m, base, map[string]any{"name": "x"}, nil); code != 404 {
			t.Fatalf("stranger %s: %d", m, code)
		}
	}
}

func jsonID(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestTransferAdminAndSignOutEverywhere(t *testing.T) {
	app, srv := newTestServer(t)
	a := newClient(t, srv)
	email, aid := a.signup()
	p, pEmail := joinMember(t, srv, a, "parent")
	pid := dbScalar[int64](t, app, "SELECT id FROM members WHERE email=$1", pEmail)

	if code := p.do("POST", "/api/family/transfer-admin", map[string]any{"member_id": pid, "password": "temp-pass-123"}, nil); code != 403 {
		t.Fatalf("parent transferred: %d", code)
	}
	if code := a.do("POST", "/api/family/transfer-admin", map[string]any{"member_id": pid, "password": "password123"}, nil); code != 200 {
		t.Fatalf("transfer: %d", code)
	}
	if got := dbScalar[string](t, app, "SELECT email FROM users WHERE id=$1", aid); got != pEmail {
		t.Fatalf("account email = %s", got)
	}
	if got := dbScalar[string](t, app, "SELECT role FROM members WHERE email=$1", email); got != roleParent {
		t.Fatalf("old admin role = %s", got)
	}

	second := newClient(t, srv)
	loginAs(t, second, email, "password123")
	kid, _ := joinMember(t, srv, a, "kid")
	if code := kid.do("POST", "/api/me/sign-out-everywhere", nil, nil); code != 200 {
		t.Fatalf("kid sign out everywhere: %d", code)
	}
	if code := a.do("POST", "/api/me/sign-out-everywhere", nil, nil); code != 200 {
		t.Fatalf("sign out everywhere: %d", code)
	}
	if x, y := a.do("GET", "/api/family", nil, nil), second.do("GET", "/api/family", nil, nil); x != 200 || y != 401 {
		t.Fatalf("this=%d other=%d", x, y)
	}
}

func postRestore(t *testing.T, tc *testClient, export []byte, fields map[string]string) int {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	f, _ := mw.CreateFormFile("file", "export.json")
	_, _ = f.Write(export)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	_ = mw.Close()
	resp, err := tc.c.Post(tc.base+"/api/import/all", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Logf("restore: %s", body)
	}
	return resp.StatusCode
}

func TestRestore(t *testing.T) {
	app, srv := newTestServer(t)
	a := newClient(t, srv)
	_, aid := a.signup()
	must := func(method, path string, body any) {
		if code := a.do(method, path, body, nil); code != 200 {
			t.Fatalf("%s %s: %d", method, path, code)
		}
	}
	cat := dbScalar[int64](t, app, "SELECT MIN(id) FROM categories WHERE account_id=$1", aid)
	must("POST", "/api/spending", map[string]any{"tx_date": "2026-01-02", "description": "Lunch", "category": dbScalar[string](t, app, "SELECT name FROM categories WHERE id=$1", cat), "amount": 500})
	var made map[string]any
	a.do("POST", "/api/bills", map[string]any{"name": "Net", "amount": 100}, &made)
	must("POST", "/api/bills/"+jsonID(made["id"])+"/payments", map[string]any{"amount": 10})
	must("POST", "/api/goals", map[string]any{"name": "Bike", "target_amount": 900, "category_id": cat})

	resp, err := a.c.Get(a.base + "/api/export/all.json")
	if err != nil {
		t.Fatal(err)
	}
	export, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	ok := map[string]string{"password": "password123", "replace": "true"}
	if code := postRestore(t, a, export, map[string]string{"password": "password123"}); code != 409 {
		t.Fatalf("restore over entries without replace: %d", code)
	}
	for i := 0; i < 2; i++ {
		if code := postRestore(t, a, export, ok); code != 200 {
			t.Fatalf("restore %d: %d", i, code)
		}
	}
	for _, table := range []string{"spending", "bills", "bill_payments", "savings_goals"} {
		if n := dbScalar[int](t, app, "SELECT COUNT(*) FROM "+table+" WHERE account_id=$1", aid); n != 1 {
			t.Fatalf("%s rows = %d", table, n)
		}
	}
	if n := dbScalar[int](t, app, "SELECT COUNT(*) FROM spending s JOIN categories c ON c.id=s.category_id AND c.account_id=s.account_id WHERE s.account_id=$1", aid); n != 1 {
		t.Fatal("spending lost its category")
	}

	// a file from one household restored into another must not point back at it
	b := newClient(t, srv)
	_, bid := b.signup()
	if code := postRestore(t, b, export, ok); code != 200 {
		t.Fatalf("restore elsewhere: %d", code)
	}
	if n := dbScalar[int](t, app, `SELECT COUNT(*) FROM spending s JOIN categories c ON c.id=s.category_id WHERE s.account_id=$1 AND c.account_id<>$1`, bid); n != 0 {
		t.Fatal("cross-household category")
	}
	if n := dbScalar[int](t, app, "SELECT COUNT(*) FROM spending WHERE account_id=$1", aid); n != 1 {
		t.Fatal("source household changed")
	}
	if code := postRestore(t, a, []byte(`{"format":"kinkit-export-v1","tables":{}}`), ok); code != 400 {
		t.Fatalf("incomplete file: %d", code)
	}
}

// Every foreign key of a restorable table must be remapped, or a crafted file
// could point at another household's rows.
func TestRestoreCoversForeignKeys(t *testing.T) {
	app := requireDB(t)
	for _, rt := range restoreTables {
		rows, err := app.DB.Query(context.Background(), `SELECT a.attname FROM pg_constraint c
			JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum = ANY(c.conkey)
			WHERE c.contype='f' AND c.conrelid=$1::regclass AND a.attname<>'account_id'`, rt.name)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var col string
			if err := rows.Scan(&col); err != nil {
				t.Fatal(err)
			}
			_, ref := rt.refs[col]
			member := false
			for _, m := range rt.members {
				member = member || m == col
			}
			if !ref && !member {
				t.Errorf("%s.%s is not remapped", rt.name, col)
			}
		}
		rows.Close()
	}
}

func TestGoogleSignIn(t *testing.T) {
	app, srv := newTestServer(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	old := googleKeyFn
	googleKeyFn = func(context.Context, string) (*rsa.PublicKey, error) { return &key.PublicKey, nil }
	t.Cleanup(func() { googleKeyFn = old })
	t.Setenv("GOOGLE_CLIENT_ID", "client-1")
	token := func(sub, email, aud string) string {
		enc := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
		body := enc(map[string]any{"alg": "RS256", "kid": "k"}) + "." + enc(map[string]any{
			"iss": "https://accounts.google.com", "aud": aud, "sub": sub, "email": email, "email_verified": true,
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()})
		sum := sha256.Sum256([]byte(body))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		return body + "." + base64.RawURLEncoding.EncodeToString(sig)
	}
	signIn := func(c *testClient, tok string) int {
		return c.do("POST", "/api/auth/google", map[string]any{"credential": tok}, nil)
	}

	email := uniqueEmail()
	sub := "sub-" + email
	g := newClient(t, srv)
	if code := signIn(g, token(sub, email, "someone-else")); code != 401 {
		t.Fatalf("wrong audience: %d", code)
	}
	if code := signIn(g, token(sub, email, "client-1")); code != 200 {
		t.Fatalf("new household: %d", code)
	}
	var me map[string]any
	g.do("GET", "/api/me", nil, &me)
	if me["has_password"] != false || me["google_linked"] != true {
		t.Fatalf("me: %v", me)
	}
	if code := g.do("DELETE", "/api/me/google", nil, nil); code != 409 {
		t.Fatalf("unlink would lock out: %d", code)
	}
	if code := g.do("DELETE", "/api/me", map[string]any{"credential": token(sub, email, "client-1")}, nil); code != 200 {
		t.Fatalf("delete with Google reauth: %d", code)
	}

	// an unverified password account is never taken over by email
	squatter := newClient(t, srv)
	victim, aid := squatter.signup()
	if code := signIn(newClient(t, srv), token("sub-"+victim, victim, "client-1")); code != 409 {
		t.Fatalf("linked an unverified account: %d", code)
	}
	if _, err := app.DB.Exec(context.Background(), "UPDATE users SET is_verified=TRUE WHERE id=$1", aid); err != nil {
		t.Fatal(err)
	}
	if code := signIn(newClient(t, srv), token("sub-"+victim, victim, "client-1")); code != 200 {
		t.Fatalf("verified account should link: %d", code)
	}
}

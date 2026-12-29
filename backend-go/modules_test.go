package main

import (
	"slices"
	"testing"
)

func TestModuleToggles(t *testing.T) {
	_, srv := newTestServer(t)
	owner := newClient(t, srv)
	owner.signup()
	kidEmail, _ := addMember(t, owner, "kid", nil)
	kid := newClient(t, srv)
	loginAs(t, kid, kidEmail, "temp-pass-123")

	var me struct {
		Off []string `json:"disabled_modules"`
	}
	if owner.do("GET", "/api/me", nil, &me); me.Off == nil || len(me.Off) != 0 {
		t.Fatalf("default: %v", me.Off)
	}
	if code := kid.do("PUT", "/api/family/modules", map[string]any{"disabled": []string{"meals"}}, nil); code != 403 {
		t.Fatalf("kid: %d", code)
	}
	for _, bad := range []any{map[string]any{}, map[string]any{"disabled": []string{"today"}}} {
		if code := owner.do("PUT", "/api/family/modules", bad, nil); code != 400 {
			t.Fatalf("%v: %d", bad, code)
		}
	}
	if code := owner.do("PUT", "/api/family/modules", map[string]any{"disabled": []string{"meals", "money", "meals"}}, nil); code != 200 {
		t.Fatalf("set: %d", code)
	}
	if kid.do("GET", "/api/me", nil, &me); !slices.Equal(me.Off, []string{"money", "meals"}) {
		t.Fatalf("kid sees: %v", me.Off)
	}

	var data struct {
		Cards map[string]widgetCard `json:"cards"`
	}
	owner.do("GET", "/api/widgets/data?types=meals,budget,chores", nil, &data)
	if data.Cards["meals"].Empty != "Meals is turned off" || data.Cards["budget"].Empty != "Money is turned off" || data.Cards["chores"].Empty != "No chores today" {
		t.Fatalf("cards: %+v", data.Cards)
	}

	var tok tvTokenRow
	owner.do("POST", "/api/tv-tokens", map[string]any{"name": "TV"}, &tok)
	var tv map[string]any
	if code := owner.do("GET", "/api/tv/data?k="+tok.Token, nil, &tv); code != 200 || tv["money_off"] != true {
		t.Fatalf("tv: %d %v", code, tv)
	}

	owner.do("PUT", "/api/family/modules", map[string]any{"disabled": []string{}}, nil)
	if owner.do("GET", "/api/me", nil, &me); len(me.Off) != 0 {
		t.Fatalf("re-enabled: %v", me.Off)
	}
}

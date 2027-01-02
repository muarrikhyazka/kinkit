package main

import (
	"strings"
	"testing"
)

func TestSpendingEvents(t *testing.T) {
	_, srv := newTestServer(t)
	c := newClient(t, srv)
	c.signup()

	add := func(date, event string, amount int) int64 {
		var out struct {
			ID int64 `json:"id"`
		}
		if code := c.do("POST", "/api/spending", map[string]any{"tx_date": date, "description": "x", "category": "Food", "amount": amount, "event": event}, &out); code != 200 {
			t.Fatalf("add: %d", code)
		}
		return out.ID
	}
	add("2026-03-04", "  Bali   Trip ", 100)
	add("2026-05-01", "bali trip", 50)
	plain := add("2026-05-02", "", 7)

	if code := c.do("POST", "/api/spending", map[string]any{"description": "x", "amount": 1, "event": strings.Repeat("a", 61)}, nil); code != 400 {
		t.Fatalf("long event: %d", code)
	}

	var rep struct {
		Events     []eventTotal    `json:"events"`
		ByCategory []eventCategory `json:"by_category"`
		ByDate     []eventDay      `json:"by_date"`
	}
	if code := c.do("GET", "/api/report/events?event=Bali+Trip", nil, &rep); code != 200 {
		t.Fatalf("report: %d", code)
	}
	if len(rep.Events) != 1 || rep.Events[0] != (eventTotal{Name: "Bali Trip", Total: 150, Count: 2, From: "2026-03-04", To: "2026-05-01"}) {
		t.Fatalf("events: %+v", rep.Events)
	}
	if len(rep.ByCategory) != 1 || rep.ByCategory[0].Total != 150 || len(rep.ByDate) != 2 {
		t.Fatalf("breakdown: %+v %+v", rep.ByCategory, rep.ByDate)
	}

	var list struct {
		Total int64 `json:"total"`
	}
	c.do("GET", "/api/spending?event=Bali+Trip", nil, &list)
	if list.Total != 2 {
		t.Fatalf("filtered list: %d", list.Total)
	}

	c.do("PATCH", "/api/spending/"+itoa(plain), map[string]any{"event": "BALI TRIP"}, nil)
	c.do("GET", "/api/spending?event=Bali+Trip", nil, &list)
	if list.Total != 3 {
		t.Fatalf("after set: %d", list.Total)
	}
	c.do("PATCH", "/api/spending/"+itoa(plain), map[string]any{"event": ""}, nil)
	c.do("GET", "/api/spending?event=Bali+Trip", nil, &list)
	if list.Total != 2 {
		t.Fatalf("after clear: %d", list.Total)
	}
}

func TestBotSpendingEvent(t *testing.T) {
	_, _, _, bot, _ := setupBotAccount(t)
	for _, name := range []string{"Bali Trip", "bali TRIP"} {
		var out struct {
			Event string `json:"event"`
		}
		if code := bot("POST", "/api/bot/spending", "", map[string]any{"tx_date": "2026-05-03", "description": "dinner", "amount": 5, "event": name}, &out); code != 200 || out.Event != "Bali Trip" {
			t.Fatalf("add: %d %+v", code, out)
		}
	}
	var recent []struct {
		Event *string `json:"event"`
	}
	if code := bot("GET", "/api/bot/spending/recent", "", nil, &recent); code != 200 || len(recent) != 2 || recent[0].Event == nil || *recent[0].Event != "Bali Trip" {
		t.Fatalf("recent: %d %+v", code, recent)
	}
}

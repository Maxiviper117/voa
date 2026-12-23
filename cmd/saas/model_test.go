package main

import (
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/app"
)

func TestDashboardDrillDown(t *testing.T) {
	s, err := app.NewStory(dashboard())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	send := func(e message) {
		t.Helper()
		if err := s.Send(e); err != nil {
			t.Fatal(err)
		}
	}
	send(message{action: period, index: 6})
	send(message{action: filterPlan, value: "Pro"})
	if m := s.Model(); m.page != subscriptions || !slices.Equal(m.results(), []int{1, 2, 6}) {
		t.Fatal(m)
	}
	send(message{action: focus})
	send(message{action: typeText, value: "LUMaλ"})
	if len(s.Model().results()) != 0 {
		t.Fatal("unexpected match")
	}
	send(message{action: erase})
	send(message{action: open, index: 2})
	if s.Model().detail != 3 {
		t.Fatal("wrong account")
	}
	send(message{action: back})
	send(message{action: typeText, value: "stale"})
	if m := s.Model(); !slices.Equal(m.results(), []int{2}) || m.focused {
		t.Fatal(m)
	}
	send(message{action: navigate, value: invoices})
	send(message{action: filter, value: "Past due"})
	if m := s.Model(); !slices.Equal(m.results(), []int{2, 5}) || m.months != 6 {
		t.Fatal(m)
	}
}

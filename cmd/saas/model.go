package main

import (
	"fmt"
	"strings"

	"github.com/Maxiviper117/voa/app"
)

type account struct {
	name, initials, plan, date, status, email string
	amount                                    int
}

var accounts = []account{
	{"Northstar", "N", "Business", "Dec 22", "Paid", "ops@northstar.example", 129},
	{"Forma Studio", "F", "Pro", "Dec 22", "Paid", "team@forma.example", 39},
	{"Luma Labs", "L", "Pro", "Dec 21", "Past due", "billing@luma.example", 39},
	{"Offset", "O", "Starter", "Dec 20", "Paid", "hello@offset.example", 9},
	{"Evergreen", "E", "Business", "Dec 19", "Paid", "ops@evergreen.example", 129},
	{"Arc & Co", "A", "Starter", "Dec 19", "Past due", "team@arc.example", 9},
	{"Tandem", "T", "Pro", "Dec 18", "Paid", "contact@tandem.example", 39},
	{"Craftworks", "C", "Business", "Dec 17", "Paid", "team@craftworks.example", 129},
}

const (
	overview      = "Overview"
	customers     = "Customers"
	subscriptions = "Subscriptions"
	invoices      = "Invoices"
)

type state struct {
	page, filter, query string
	months, detail      int
	focused             bool
	session             uint64
}
type intent uint8

const (
	navigate intent = iota + 1
	period
	filter
	open
	back
	focus
	typeText
	erase
	clearSearch
	filterPlan
)

type message struct {
	action intent
	value  string
	index  int
}

func (m state) results() []int {
	var rows []int
	q := strings.ToLower(strings.TrimSpace(m.query))
	for i, r := range accounts {
		if m.filter != "" && m.filter != r.status && m.filter != r.plan {
			continue
		}
		if strings.Contains(strings.ToLower(r.name+" "+r.email+" "+r.plan), q) {
			rows = append(rows, i)
		}
	}
	return rows
}

func update(m state, e message) app.Step[state, message, app.None] {
	if e.action != typeText && e.action != erase {
		m.focused = false
		m.session++
	}
	switch e.action {
	case navigate:
		m.page = e.value
		m.query = ""
		m.filter = ""
		m.detail = 0
	case filterPlan:
		m = state{page: subscriptions, filter: e.value, months: m.months, session: m.session}
	case period:
		m.months = e.index
	case filter:
		m.filter = e.value
	case open:
		if e.index >= 0 && e.index < len(accounts) {
			m.detail = e.index + 1
		}
	case back:
		m.detail = 0
	case focus:
		m.focused = true
	case clearSearch:
		m.query = ""
		m.focused = true
	case typeText:
		if m.focused {
			q := []rune(m.query + strings.ReplaceAll(e.value, "\n", ""))
			m.query = string(q[:min(len(q), 28)])
		}
	case erase:
		if m.focused && m.query != "" {
			q := []rune(m.query)
			m.query = string(q[:len(q)-1])
		}
	}
	return app.Next[state, message, app.None](m)
}

func dashboard() app.Program[state, message] {
	return app.Program[state, message]{Window: app.Window{Title: "Pulse  /  Subscription workspace", Width: 1280, Height: 860}, Initial: state{page: overview, months: 12}, Clone: func(m state) state { return m }, Feature: app.Reduce[state, message, app.None](update), View: view}
}
func resultCount(n int) string {
	if n == 1 {
		return "1 result"
	}
	return fmt.Sprintf("%d results", n)
}

package main

import (
	"fmt"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

func tools(v *actions, m state) *ui.Node {
	if m.focused {
		v.Focus(ui.KeyRef{ID: 1, Epoch: m.session}, m.session, func(text string, backspace bool) message {
			if backspace {
				return message{action: erase}
			}
			return message{action: typeText, value: text}
		})
	}
	cls := card + " flex-row items-center px-3 gap-3 w-96 h-11"
	if m.focused {
		cls += " border-indigo-500"
	}
	editor := ui.Editor(m.query, "flex-1 "+muted, m.focused)
	if m.query == "" && !m.focused {
		editor = ui.Text("Search by name, email or plan", muted)
	}
	search := v.Action("search", ui.Box(cls, ui.Icon("lucide/search", "size-4 text-slate-500"), editor), message{action: focus})
	bar := ui.Box(row+" gap-2", search)
	if m.query != "" {
		bar.Children = append(bar.Children, v.Action("clear", ui.Button("Clear", "h-10 w-16 "+muted, nil), message{action: clearSearch}))
	}
	bar.Children = append(bar.Children, ui.Box("flex-1"))
	options := []string{"Paid", "Past due"}
	if m.page == subscriptions {
		options = planNames
	}
	for _, key := range append([]string{""}, options...) {
		label, cls := key, card+" "+ink
		if key == "" {
			label = "All"
		}
		if m.filter == key {
			cls = "bg-indigo-600 text-white rounded-lg"
		}
		bar.Children = append(bar.Children, v.Action(label, ui.Button(label, "px-4 h-10 font-semibold text-sm "+cls, nil), message{action: filter, value: key}))
	}
	return bar
}
func table(v *actions, m state) *ui.Node {
	rows := m.results()
	top := ui.Box(row + " justify-between h-8")
	if m.page == overview {
		rows = rows[:min(len(rows), 4)]
		top.Children = []*ui.Node{ui.Text("Recent customers", heading), v.Action("view-all", ui.Button("View all  →", "w-24 h-8 text-sm text-indigo-600 font-semibold", nil), message{action: navigate, value: customers})}
	} else {
		top.Children = []*ui.Node{ui.Text(resultCount(len(rows)), heading), ui.Text("December 2026", muted)}
	}
	first := "Customer"
	if m.page == invoices {
		first = "Invoice"
	}
	header := ui.Box(row + " h-9 px-3 rounded-md bg-zinc-50")
	for i, s := range []string{first, "Plan", "Last invoice", "Payment", "Monthly fee"} {
		header.Children = append(header.Children, ui.Text(s, []string{"flex-1", "w-36", "w-40", "w-40", "w-32"}[i]+" text-xs font-semibold text-slate-500"))
	}
	list := ui.Box(card+" p-5 gap-2 flex-1", top, header)
	for _, id := range rows {
		r := accounts[id]
		label := r.name
		if m.page == invoices {
			label = fmt.Sprintf("INV-%04d   %s", 2198-id, label)
		}
		line := ui.Box(row+" h-11 px-3", ui.Box(row+" flex-1 gap-3", badge(id), ui.Text(label, "text-sm font-semibold "+ink)), ui.Text(r.plan, "w-36 "+muted), ui.Text(r.date+", 2026", "w-40 "+muted), ui.Box(row+" w-40", status(r)), ui.Text(fmt.Sprintf("$%d.00", r.amount), "w-24 text-sm font-semibold "+ink), ui.Text("›", "w-8 text-xl text-slate-400"))
		list.Children = append(list.Children, v.Action(fmt.Sprintf("record-%d", id), line, message{action: open, index: id}))
	}
	if len(rows) == 0 {
		list.Children = append(list.Children, ui.Box("h-32 items-center justify-center", ui.Text("No matching accounts", muted)))
	}
	return list
}
func badge(id int) *ui.Node {
	pair := [][2]style.Color{{0xe8e5ff, 0x5943cb}, {0xffebda, 0xb35422}, {0xd8f5ec, 0x08745e}, {0xe1edff, 0x285aba}}[id%4]
	return avatar(accounts[id].initials, pair[0], pair[1])
}
func status(r account) *ui.Node {
	if r.status == "Paid" {
		return pill("Paid", 0xe3f8ef, 0x087b59)
	}
	return pill("Past due", 0xffefdc, 0x9d5109)
}
func details(r account, id int) *ui.Node {
	out := ui.Box(card+" p-6 gap-5", ui.Box(row+" gap-3", badge(id), ui.Text(r.name, heading), ui.Box("flex-1"), status(r)))
	for _, field := range [][2]string{{"Billing email", r.email}, {"Subscription", r.plan}, {"Monthly fee", fmt.Sprintf("$%d.00", r.amount)}, {"Invoice", fmt.Sprintf("INV-%04d", 2198-id)}, {"Issued", r.date + ", 2026"}} {
		out.Children = append(out.Children, ui.Box("h-[1px] bg-zinc-100"), ui.Box(row+" gap-4", ui.Text(field[0], "w-48 "+muted), ui.Text(field[1], "text-sm font-semibold "+ink)))
	}
	return out
}

package main

import (
	"fmt"
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

const (
	violet  style.Color = 0x6647ed
	navy    style.Color = 0x191931
	ink                 = "text-slate-900"
	muted               = "text-sm text-slate-500"
	heading             = "text-lg font-semibold text-slate-900"
	card                = "bg-white border border-zinc-200 rounded-xl"
	row                 = "flex-row items-center"
)

type actions = app.View[message]

func paint(n *ui.Node, color style.Color) *ui.Node { n.Style.BG = color; return n }
func tint(n *ui.Node, color style.Color) *ui.Node  { n.Style.FG = color; return n }
func pill(text string, bg, fg style.Color) *ui.Node {
	return paint(ui.Box(row+" px-2 h-6 rounded-full", tint(ui.Text(text, "text-xs font-semibold"), fg)), bg)
}
func avatar(s string, bg, fg style.Color) *ui.Node {
	return paint(ui.Box("size-8 rounded-lg justify-center items-center", tint(ui.Text(s, "text-sm font-bold"), fg)), bg)
}
func sidebar(v *actions, m state) *ui.Node {
	logo := paint(ui.Box("size-9 items-center justify-center rounded-xl", ui.Icon("lucide/zap", "size-6 text-white")), violet)
	side := paint(ui.Box("w-56 px-4 py-7 gap-2", ui.Box(row+" px-3 gap-3", logo, ui.Text("Pulse", "text-2xl font-bold text-white")),
		ui.Box("h-5"), paint(ui.Box(row+" gap-3 rounded-lg p-3", avatar("S", 0xd9d6ff, 0x5436cc), ui.Box("gap-1", ui.Text("Studio West", "text-white font-semibold text-sm"), ui.Text("Demo workspace", "text-xs text-slate-400"))), 0x292943),
		ui.Box("h-5"), ui.Box("px-3 h-7", ui.Text("WORKSPACE", "text-xs font-semibold text-slate-400"))), navy)
	for i, page := range []string{overview, customers, subscriptions, invoices} {
		color := "text-slate-300"
		if page == m.page {
			color = "text-white"
		}
		icon := ui.Icon([]string{"grid", "heroicons/folder", "lucide/zap", "folder"}[i], "size-4 "+color)
		if i == 1 {
			icon = ui.Box("size-4 items-center justify-center gap-0.5", ui.Box("size-1.5 rounded-full border border-slate-300"), ui.Box("w-3 h-1.5 rounded-md border border-slate-300"))
		}
		item := ui.Box(row+" px-3 gap-3 h-11 rounded-lg", icon, ui.Text(page, "text-sm font-semibold "+color))
		if page == m.page {
			paint(item, violet)
		}
		if page == invoices {
			item.Children = append(item.Children, ui.Box("flex-1"), pill("2", 0x41385c, 0xfdd5ae))
		}
		side.Children = append(side.Children, v.Action(page, item, message{action: navigate, value: page}))
	}
	side.Children = append(side.Children, ui.Box("flex-1"), ui.Box("px-3 gap-4", paint(ui.Box("h-[1px]"), 0x35354b), ui.Box(row+" gap-3", avatar("JD", 0xd8d6ff, 0x4736ae), ui.Box("gap-1", ui.Text("Jamie Davis", "text-sm text-white font-semibold"), ui.Text("Administrator", "text-xs text-slate-400")))))
	return side
}
func view(v *actions, m state) *ui.Node {
	main := ui.Box("flex-1 px-8 py-6 gap-5")
	title := m.page
	if m.detail != 0 {
		title = accounts[m.detail-1].name
	}
	top := ui.Box(row+" justify-between h-10", ui.Text(title, "text-3xl font-bold "+ink))
	if m.detail != 0 {
		top.Children = append(top.Children, v.Action("back", ui.Button("Back to "+m.page, "px-4 h-10 text-sm font-semibold "+ink+" "+card, nil), message{action: back}))
		main.Children = append(main.Children, top, details(accounts[m.detail-1], m.detail-1))
	} else if m.page == overview {
		top.Children = append(top.Children, ui.Box(row+" gap-3", ui.Text("Dec 2026", muted), v.Action("all-invoices", paint(ui.Button("View invoices", "w-32 h-10 text-white rounded-lg font-semibold text-sm", nil), violet), message{action: navigate, value: invoices})))
		main.Children = append(main.Children, top, metrics(), ui.Box("flex-row gap-5 h-[278px]", chart(v, m), plans(v)), table(v, m))
	} else {
		top.Children = append(top.Children, ui.Text(fmt.Sprintf("%d recent accounts", len(accounts)), muted))
		main.Children = append(main.Children, top, tools(v, m), table(v, m))
	}
	return ui.Box("flex-row bg-zinc-50", sidebar(v, m), main)
}

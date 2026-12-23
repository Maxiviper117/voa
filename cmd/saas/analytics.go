package main

import (
	"fmt"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

func metrics() *ui.Node {
	out := ui.Box("flex-row gap-5 h-28")
	for _, metric := range []struct {
		title, value, trend string
		bars                []int
		color               style.Color
	}{
		{"Monthly recurring revenue", "$48,186", "+12.7%", []int{12, 19, 14, 22, 21, 31, 23, 29, 34, 42}, violet},
		{"Active subscriptions", "1,284", "+8.3%", []int{18, 14, 24, 19, 29, 24, 34, 31, 39, 43}, 0x12a88c},
		{"New customers", "156", "+16.4%", []int{12, 22, 14, 27, 19, 32, 25, 38, 27, 40}, 0xef904e},
	} {
		bars := ui.Box("flex-row gap-0.5 h-12")
		for _, h := range metric.bars {
			bars.Children = append(bars.Children, ui.Box("justify-end", paint(ui.Box(fmt.Sprintf("rounded w-1.25 h-[%dpx]", h)), metric.color)))
		}
		out.Children = append(out.Children, ui.Box(card+" flex-1 px-5 py-4 gap-2", ui.Text(metric.title, muted+" font-semibold"), ui.Box(row+" gap-2", ui.Text(metric.value, "text-3xl font-bold "+ink), pill(metric.trend, 0xe3f8ef, 0x087b59), ui.Box("flex-1"), bars)))
	}
	return out
}

func chart(v *actions, m state) *ui.Node {
	choices := ui.Box(row + " bg-zinc-100 rounded-lg p-1 gap-1")
	for _, n := range []int{6, 12} {
		text := fmt.Sprintf("%dM", n)
		cls := "w-11 h-7 text-xs font-semibold rounded-md text-slate-500"
		if m.months == n {
			cls += " bg-white text-slate-900"
		}
		choices.Children = append(choices.Children, v.Action(text, ui.Button(text, cls, nil), message{action: period, index: n}))
	}
	title := ui.Box(row+" justify-between", ui.Text("Recurring revenue", heading), choices)
	grid := ui.Box("justify-between py-2")
	for range 5 {
		grid.Children = append(grid.Children, ui.Box("h-[1px] bg-zinc-100"))
	}
	labels := ui.Box("w-12 justify-between")
	for _, s := range []string{"$60k", "$45k", "$30k", "$15k", "$0"} {
		labels.Children = append(labels.Children, ui.Text(s, "text-xs text-slate-500"))
	}
	bars := ui.Box("flex-row px-1 py-2")
	ticks := ui.Box("flex-row px-1")
	values := []int{18_100, 22_600, 20_500, 27_900, 26_300, 32_800, 36_400, 31_600, 39_900, 42_400, 42_775, 48_186}
	for i := 12 - m.months; i < 12; i++ {
		name := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}[i]
		color := style.Color(0xbfb5fa)
		if i == 11 {
			color = violet
		}
		width := 26
		if m.months == 6 {
			width = 48
		}
		bar := paint(ui.Box(fmt.Sprintf("w-[%dpx] h-[%dpx] rounded-md", width, values[i]*146/60000)), color)
		bars.Children = append(bars.Children, ui.Box("flex-1 items-center justify-end", bar))
		ticks.Children = append(ticks.Children, ui.Box("flex-1 items-center", ui.Text(name, "text-xs text-slate-500")))
	}
	return ui.Box(card+" flex-1 p-5 gap-3", title, ui.Box("flex-row h-[162px]", labels, ui.Box("stack flex-1", grid, bars)), ui.Box("flex-row", ui.Box("w-12"), ui.Box("flex-1", ticks)))
}

var planNames = []string{"Starter", "Pro", "Business"}

func plans(v *actions) *ui.Node {
	colors := []style.Color{violet, 0x24b99d, 0xffb36e}
	bar := ui.Box("flex-row gap-1 h-4")
	data := ui.Box("gap-2")
	for i, n := range []int{642, 449, 193} {
		name := planNames[i]
		part := ui.Box("rounded")
		part.Style.W = float64(n) * 280 / 1284
		bar.Children = append(bar.Children, paint(part, colors[i]))
		item := ui.Box(row+" h-9 gap-3", paint(ui.Box("size-2.5 rounded-full"), colors[i]), ui.Text(name, "text-sm font-semibold "+ink), ui.Box("flex-1"), ui.Text(fmt.Sprint(n), "text-sm font-semibold "+ink), ui.Text(fmt.Sprintf("%.0f%%", float64(n)*100/1284), "w-10 "+muted))
		data.Children = append(data.Children, v.Action("plan-"+name, item, message{action: filterPlan, value: name}))
	}
	return ui.Box(card+" w-[332px] p-5 gap-4", ui.Text("Subscription mix", heading), ui.Text("1,284 active plans", muted), bar, data)
}

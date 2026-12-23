package main

import (
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/ui"
	"path/filepath"
	"testing"
)

func BenchmarkTitle(b *testing.B) {
	store, err := load(filepath.Join(b.TempDir(), "data.json"))
	if err != nil {
		b.Fatal(err)
	}
	for _, full := range []bool{false, true} {
		name := "patch"
		if full {
			name = "full"
		}
		b.Run(name, func(b *testing.B) {
			p := workspace(store, 0)
			p.History = &app.History[model, message]{}
			if full {
				p.Template = nil
				p.Project = func(q *app.Projections[model]) func(*app.View[message], model) *ui.Node {
					title := app.Select(q, func(m model) string { return m.Editor.Model.Title })
					shape := app.Select(q, projectPage)
					return func(v *app.View[message], _ model) *ui.Node {
						state := shape.Preview()
						state.Editor.Model.Title = title.Preview()
						return page(v, state)
					}
				}
			}
			s, err := app.NewStory(p)
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := s.Send(p.Initial.edit(edit{Kind: "change", Text: []string{"alpha", "beta"}[i%2]})); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			log := p.History.Entries()
			last := log[len(log)-1]
			b.ReportMetric(float64(last.Patches)/float64(b.N), "patches/op")
			b.ReportMetric(float64(last.Evaluations-2)/float64(b.N), "selectors/op")
		})
	}
}

func TestTitlePatch(t *testing.T) {
	data, err := load(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	p := workspace(data, 0)
	p.History = &app.History[model, message]{}
	s, err := app.NewStory(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Send(message{Kind: "focus", ID: 2}); err != nil {
		t.Fatal(err)
	}
	before, err := s.Scene()
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"A", "λ"} {
		if err = s.Send(p.Initial.edit(edit{Kind: "insert", Text: text})); err != nil {
			t.Fatal(err)
		}
	}
	after, err := s.Scene()
	if err != nil {
		t.Fatal(err)
	}
	get := func(scene ui.Scene) *ui.Node {
		tree, err := ui.MountScene(scene.Root, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tree.Nodes["title"]
	}
	old, n := get(before), get(after)
	entries := p.History.Entries()
	if n.Label != old.Label+"Aλ" || n.Caret != old.Caret+2 || after.FocusToken != before.FocusToken || entries[2].Patches != 2 || entries[2].Invalidations-entries[0].Invalidations != 2 {
		t.Fatal(n.Label, n.Caret, entries)
	}
}

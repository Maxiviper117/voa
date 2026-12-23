package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/ui"
)

func workspace(s *store, renderer ui.Renderer) app.Program[model, message] {

	return app.Program[model, message]{
		Window:  app.Window{Title: "Voa Projects", Width: 1160, Height: 780, Renderer: renderer},
		Initial: initial(rand.Text(), s.data.Titles),
		Clone:   clone, Feature: app.Reduce[model, message, app.None](update),
		Project: func(p *app.Projections[model]) func(*app.View[message], model) *ui.Node {
			title := app.SelectLabel(p, "title", func(m model) string { return m.Editor.Model.Title })
			selected := app.Select(p, func(m model) int { return len(m.Selected) })
			return func(v *app.View[message], m model) *ui.Node {
				m.Editor.Model.Title = title.Preview()
				return page(v, m, fmt.Sprintf("%d selected", selected.Preview()))
			}
		},
		Scopes: func(m model) app.Tree { return m.Tree },
		Failure: func(r app.Request, reason app.Failure) message {
			if r.Kind == "search" {
				return message{Kind: "searchFailed"}
			}
			kind := "unknown"
			if reason == app.Rejected {
				kind = "rejected"
			}
			return message{Kind: "edit", Edit: app.Addressed[edit]{Parent: r.Parent, Child: r.Owner, Message: edit{Kind: kind, Operation: r.Operation}}}
		},
		Service: s.service, Watch: watchClock,
		Subscriptions: func(m model) []app.Subscription {
			if !m.ShowSettings {
				return nil
			}
			return []app.Subscription{{Owner: m.Settings, Key: "clock", Kind: "time", Payload: fmt.Sprint(m.Compact)}}
		},
		Fault: func(err error) { log.Print(err) },
	}
}

func main() {
	dir := flag.String("capture", "", "exercise native interactions in a temporary workspace")
	mode := flag.String("renderer", "auto", "auto, cpu or gpu")
	flag.Parse()
	renderer, ok := map[string]ui.Renderer{"auto": ui.Auto, "cpu": ui.CPU, "gpu": ui.GPU}[*mode]
	if !ok {
		log.Fatal("invalid renderer")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	path := filepath.Join(base, "voa", "workspace.json")
	if *dir != "" {
		if err = os.MkdirAll(*dir, 0755); err != nil {
			log.Fatal(err)
		}
		data, e := os.MkdirTemp(*dir, "fixture-")
		if e != nil {
			log.Fatal(e)
		}
		path = filepath.Join(data, "projects.json")
	}
	s, err := load(path)
	if err != nil {
		log.Fatal(err)
	}
	p := workspace(s, renderer)
	if *dir == "" {
		if err = app.Run(context.Background(), p); err != nil {
			log.Fatal(err)
		}
		return
	}
	s.dropReply = true
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	report, err := app.Play(ctx, p,
		app.Interaction{Click: "row1/select"}, app.Interaction{Click: "row2/select"}, app.Interaction{Click: "undo"}, app.Interaction{Click: "row3/open"},
		app.Interaction{Click: "title"}, app.Interaction{Text: " Plus"}, app.Interaction{Click: "save"},
		app.Interaction{WaitFor: "Unknown", Capture: filepath.Join(*dir, "unknown.png"), Click: "check"},
		app.Interaction{WaitFor: "Saved", Click: "next"}, app.Interaction{Click: "prev"},
		app.Interaction{Click: "search"}, app.Interaction{Text: "Atlas"}, app.Interaction{WaitFor: "1–10 of 200", Click: "settings"}, app.Interaction{Click: "density"},
		app.Interaction{Capture: filepath.Join(*dir, "projects.png")})
	if err != nil {
		log.Fatalf("revision %d: %v", report.Revision, err)
	}
	saved, err := load(path)
	if err != nil || saved.data.Titles[3] != "Beacon project 0003 Plus" || len(saved.data.Operations) != 1 {
		log.Fatal("save mismatch", err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(report); err != nil {
		log.Fatal(err)
	}
}

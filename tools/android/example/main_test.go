package main

import (
	"testing"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/ui"
)

func label(n ui.SceneNode, key string) string {
	if len(n.Label) >= len(key) && n.Label[:len(key)] == key {
		return n.Label
	}
	for _, child := range n.Children {
		if text := label(child, key); text != "" {
			return text
		}
	}
	return ""
}

func TestIndependentCounter(t *testing.T) {
	first, err := app.NewStory(program())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if err := first.Control(ui.ControlInput{Kind: 5, Key: 9}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := first.Control(ui.ControlInput{Kind: 5, Key: 13}); err != nil {
			t.Fatal(err)
		}
	}
	second, err := app.NewStory(program())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	a, err := first.Scene()
	if err != nil {
		t.Fatal(err)
	}
	b, err := second.Scene()
	if err != nil {
		t.Fatal(err)
	}
	if first.Model().Count != 2 || second.Model().Count != 0 ||
		label(a.Root, "Count:") != "Count: 2" || label(b.Root, "Count:") != "Count: 0" {
		t.Fatalf("independent app state or view incorrect: %v %v", first.Model(), second.Model())
	}
}

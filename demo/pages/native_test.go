package pages

import (
	"context"
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/ui"
	"os"
	"testing"
	"time"
)

func TestNativeGalleries(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("set VOA_ACTOR_NATIVE to cpu, gpu or auto")
	}
	backend := map[string]ui.Renderer{"cpu": ui.CPU, "gpu": ui.GPU, "auto": ui.Auto}[mode]
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	k := NewKitchen()
	k.Window.Renderer = backend
	_, err := app.Play(ctx, k, app.Interaction{Click: "Name"}, app.Interaction{Text: " Q"}, app.Interaction{Click: "Save changes"}, app.Interaction{WaitFor: "Saved preferences for Alex Q"}, app.Interaction{Click: "Reset"}, app.Interaction{WaitFor: "Preferences reset"},
		app.Interaction{Click: "Toggle sidebar"}, app.Interaction{WaitFor: "»"},
		app.Interaction{Click: "Feature index"}, app.Interaction{Click: "Find a behavior"},
		app.Interaction{Text: "createVirtualizer"}, app.Interaction{WaitFor: "createVirtualizer"},
		app.Interaction{Click: "Open example"}, app.Interaction{Click: "Next 5"}, app.Interaction{WaitFor: "item-0006"},
		app.Interaction{Click: "Agent actions"}, app.Interaction{Click: "Agent toggle"}, app.Interaction{WaitFor: "Applied through shared control"},
		app.Interaction{Click: "Toggle sidebar"}, app.Interaction{WaitFor: "Collapse sidebar"},
		app.Interaction{Click: "Gallery"}, app.Interaction{WaitFor: "Component kitchen sink"})
	if err != nil {
		t.Fatal(err)
	}
	b := NewBehaviorLab()
	b.Window.Renderer = backend
	_, err = app.Play(ctx, b, app.Interaction{Click: "Search projects"}, app.Interaction{Text: "atl"}, app.Interaction{Key: 13}, app.Interaction{WaitFor: "Selected: atlas"}, app.Interaction{Click: "Next 5"}, app.Interaction{WaitFor: "item-0006"}, app.Interaction{Click: "Agent toggle"}, app.Interaction{WaitFor: "Applied through shared control"})
	if err != nil {
		t.Fatal(err)
	}
}

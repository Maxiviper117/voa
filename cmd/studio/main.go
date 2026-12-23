package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/demo/pages"
)

func main() {
	dir := flag.String("capture", "", "run native counter interactions and capture PNGs")
	flag.Parse()
	p := pages.NewStudio()
	if *dir == "" {
		if err := app.Run(context.Background(), p); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(*dir, 0755); err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	inc := app.Interaction{Click: "+  Increment"}
	_, err := app.Play(ctx, p,
		app.Interaction{Capture: filepath.Join(*dir, "before.png")}, inc, inc, inc,
		app.Interaction{WaitFor: "6"}, app.Interaction{WaitFor: "Odd", Capture: filepath.Join(*dir, "signal-ui.png"), Click: "Switch source"},
		app.Interaction{WaitFor: "Counter B"}, app.Interaction{WaitFor: "20"}, inc,
		app.Interaction{WaitFor: "22", Click: "Reset"}, app.Interaction{WaitFor: "Counter A"}, app.Interaction{WaitFor: "0"})
	if err != nil {
		log.Fatal(err)
	}
}

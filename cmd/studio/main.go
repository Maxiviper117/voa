package main

import (
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/demo/pages"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"os"
	"path/filepath"
)

func main() {
	capture := flag.String("capture", "", "capture directory; run real SDL click events and exit")
	flag.Parse()
	d := pages.NewStudio()
	defer d.Scope.Dispose()
	w, err := ui.Open("Voa - Reactivity playground", 1160, 700)
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	if err = w.Present(d.Root, ""); err != nil {
		log.Fatal(err)
	}
	if *capture != "" {
		if err = os.MkdirAll(*capture, 0755); err != nil {
			log.Fatal(err)
		}
		shot := func(name string) {
			if err := w.Present(d.Root, filepath.Join(*capture, name)); err != nil {
				log.Fatal(err)
			}
		}
		click := func(name string) {
			if err := w.ClickEvent(d.Root, name); err != nil {
				log.Fatal(err)
			}
			if err := w.Present(d.Root, ""); err != nil {
				log.Fatal(err)
			}
		}
		shot("before.png")
		p := d.Runtime.Patches
		for i := 0; i < 3; i++ {
			click("+  Increment")
		}
		if d.Count.Peek() != 3 || d.Root.Find("6") == nil || d.Root.Find("Odd") == nil {
			log.Fatal("native event failed to propagate")
		}
		shot("signal-ui.png")
		fmt.Printf("Three native queued clicks: count=%d, derived=6, parity=Odd, changed labels=%d, stable root=%p\n", d.Count.Peek(), d.Runtime.Patches-p, d.Root)
		click("Switch source")
		if d.Root.Find("20") == nil || d.Root.Find("Counter B") == nil {
			log.Fatal("dynamic source did not switch")
		}
		click("+  Increment")
		if d.Alt.Peek() != 11 || d.Count.Peek() != 3 || d.Root.Find("22") == nil {
			log.Fatal("wrong source updated")
		}
		click("Reset")
		if d.Count.Peek() != 0 || d.Alt.Peek() != 10 || !d.Choose.Peek() {
			log.Fatal("reset failed")
		}
		fmt.Println("Dynamic dependencies and reset verified through SDL events.")
		return
	}
	for {
		kind, changed := w.Event(d.Root, 100)
		if kind == 1 {
			return
		}
		if changed {
			if err := w.Present(d.Root, ""); err != nil {
				log.Fatal(err)
			}
		}
	}
}

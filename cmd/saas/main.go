// Command saas demonstrates a subscription dashboard with local sample data.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/Maxiviper117/voa/app"
)

func main() {
	dir := flag.String("capture", "", "exercise the dashboard and save native screenshots")
	flag.Parse()
	p := dashboard()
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
	_, err := app.Play(ctx, p,
		app.Interaction{Capture: filepath.Join(*dir, "overview.png"), Click: "6M"},
		app.Interaction{WaitFor: "Jul", Click: "Customers"},
		app.Interaction{Click: "search"}, app.Interaction{Text: "luma"},
		app.Interaction{WaitFor: "1 result", Capture: filepath.Join(*dir, "customers.png"), Click: "record-2"},
		app.Interaction{WaitFor: "billing@luma.example", Capture: filepath.Join(*dir, "details.png"), Click: "back"},
		app.Interaction{Click: "Invoices"}, app.Interaction{Click: "Past due"},
		app.Interaction{WaitFor: "2 results", Capture: filepath.Join(*dir, "invoices.png")})
	if err != nil {
		log.Fatal(err)
	}
}

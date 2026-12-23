package main

import (
	"context"
	"flag"
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/demo/fixtures"
	"log"
)

func main() {
	mode := flag.String("backend", "software", "report renderer, software or accelerated")
	report := flag.String("report", "", "run isolated painter benchmark")
	flag.Parse()
	if *report != "" {
		fixtures.TaskReport(*mode, *report)
		return
	}
	if err := app.Run(context.Background(), tasks(1000)); err != nil {
		log.Fatal(err)
	}
}

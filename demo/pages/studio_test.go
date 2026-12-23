package pages

import (
	"github.com/Maxiviper117/voa/app"
	"testing"
)

func TestCounterSources(t *testing.T) {
	s, err := app.NewStory(NewStudio())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, action := range []CounterAction{increment, increment, toggle, decrement} {
		if err := s.Send(action); err != nil {
			t.Fatal(err)
		}
	}
	if s.Model() != (Studio{2, 9, true}) {
		t.Fatal(s.Model())
	}
	if err := s.Send(reset); err != nil || s.Model() != NewStudio().Initial {
		t.Fatal(s.Model(), err)
	}
}

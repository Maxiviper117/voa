package main

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	data, err := manifest("com.example.counter", `Counter & "Co" <2>`)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ID  string `xml:"package,attr"`
		App struct {
			Label    string `xml:"label,attr"`
			Activity struct {
				Name string `xml:"name,attr"`
			} `xml:"activity"`
		} `xml:"application"`
	}
	if err := xml.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "com.example.counter" || m.App.Activity.Name != activity || m.App.Label != `Counter & "Co" <2>` {
		t.Fatalf("wrong manifest identity or label: %+v", m)
	}
	for _, id := range []string{"", "one", "com.1example", "com.Example", "com/x.y", "io.voa.appprobe", "io.voa.fontprobe", "a." + strings.Repeat("b", 254)} {
		if _, err := manifest(id, "Counter"); err == nil {
			t.Fatalf("accepted invalid ID %q", id)
		}
	}
	for _, label := range []string{"", "@string/name", "?attr/name", " bad", "bad ", "line\nbreak", "\xff", strings.Repeat("a", 81)} {
		if _, err := manifest("com.example.counter", label); err == nil {
			t.Fatalf("accepted invalid label %q", label)
		}
	}
}

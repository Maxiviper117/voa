package behavior

import (
	"reflect"
	"testing"
)

func TestTreeCollection(t *testing.T) {
	nodes, e := TreeFromPaths([]string{"src/ui/a.go", "src/ui/b.go", "readme.md"})
	if e != nil || len(nodes) != 5 {
		t.Fatal(nodes, e)
	}
	tr, e := NewTreeCollection(nodes)
	if e != nil {
		t.Fatal(e)
	}
	rows := VisibleTreeRows(tr, map[string]bool{"src": true, "src/ui": true})
	if len(rows) != 5 || rows[2].Node.ID != "src/ui/a.go" || rows[2].Level != 2 {
		t.Fatal(rows)
	}
	if v, ok := tr.Level("src/ui/b.go"); !ok || v != 2 {
		t.Fatal(v, ok)
	}
	if n, ok := tr.Parent("src/ui"); !ok || n.ID != "src" || len(tr.Children("src/ui")) != 2 {
		t.Fatal(n, ok)
	}
	if _, e := NewTreeCollection([]TreeNode{{ID: "a", Parent: "b"}, {ID: "b", Parent: "a"}}); e == nil {
		t.Fatal("cycle")
	}
	if _, e := NewTreeCollection([]TreeNode{{ID: "a", Parent: "missing"}}); e == nil {
		t.Fatal("orphan")
	}
	if _, e := TreeFromPaths([]string{"../bad"}); e == nil {
		t.Fatal("invalid path")
	}
	data, e := TreeDataNodes([]TreeDataNode{{ID: "p", Children: []TreeDataNode{{ID: "c"}}}})
	if e != nil || len(data) != 2 || data[1].Parent != "p" {
		t.Fatal(data, e)
	}
}
func TestTreeMixedAndDisabled(t *testing.T) {
	tr, e := NewTreeCollection([]TreeNode{{ID: "r"}, {ID: "a", Parent: "r"}, {ID: "b", Parent: "r", Disabled: true}})
	if e != nil {
		t.Fatal(e)
	}
	old := map[string]bool{}
	next, e := ToggleTreeChecked(tr, old, "r")
	if e != nil || len(old) != 0 || !reflect.DeepEqual(next, map[string]bool{"a": true}) || TreeCheckedStates(tr, next)["r"] != TreeMixed {
		t.Fatal(next, e)
	}
	next, e = ToggleTreeChecked(tr, next, "b")
	if e != nil || next["b"] {
		t.Fatal("disabled")
	}
	again, err := ToggleTreeChecked(tr, next, "r")
	if err != nil || again["a"] {
		t.Fatal("mixed disabled branch cannot toggle back", again, err)
	}
	both := map[string]bool{"a": true, "b": true}
	if TreeCheckedStates(tr, both)["r"] != TreeChecked {
		t.Fatal("checked")
	}
	next, e = ToggleTreeChecked(tr, both, "r")
	if e != nil || next["a"] || !next["b"] {
		t.Fatal(next, e)
	}
}

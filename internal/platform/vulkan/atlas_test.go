package vulkan

import "testing"

func TestAtlasJournalBound(t *testing.T) {
	a := Atlas{Revision: 1}
	for i := uint64(2); i <= 300; i++ {
		if !a.Record(i, 0, 0, 2, 2) {
			t.Fatal(i)
		}
	}
	if a.Base != 44 || len(a.Changes) != 256 || a.Revision != 300 || a.Changes[0].Revision != 45 {
		t.Fatal(a.Base, len(a.Changes), a.Revision)
	}
	if a.Record(300, 0, 0, 1, 1) || a.Record(301, 1023, 1023, 2, 1) {
		t.Fatal("invalid change accepted")
	}
}

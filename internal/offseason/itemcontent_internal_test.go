package offseason

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// Every data item's description names each attribute it raises with its
// amount ("Contact +5"), so a changed amount can't leave a stale
// description (E19.2 §5.2).
func TestItemDescriptionsAreHonest(t *testing.T) {
	cat, err := LoadItems(os.DirFS("../../content/items"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.byID) < 18 {
		t.Fatalf("%d data items", len(cat.byID))
	}
	for _, id := range cat.IDs() {
		d := cat.byID[id].def
		for _, ch := range d.Changes {
			for _, e := range ch.Effects {
				if want := fmt.Sprintf("%s +%d", e.Attr, e.Add); !strings.Contains(d.Description, want) {
					t.Errorf("%s: description %q doesn't say %q", id, d.Description, want)
				}
			}
		}
	}
}

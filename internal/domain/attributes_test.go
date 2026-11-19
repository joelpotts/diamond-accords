package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRegistryInvariants(t *testing.T) {
	defs := AllAttrs()
	if len(defs) != 28 {
		t.Fatalf("got %d attributes, want 28", len(defs))
	}
	seen := map[string]bool{}
	for i, d := range defs {
		if d.ID != AttrID(i) {
			t.Errorf("registry[%d] has ID %d (copy-paste error?)", i, d.ID)
		}
		if d.Key == "" {
			t.Errorf("registry[%d] (%d) has no entry", i, d.ID)
		}
		if seen[d.Key] {
			t.Errorf("duplicate key %q", d.Key)
		}
		seen[d.Key] = true
		if d.Min >= d.Max || d.Default < d.Min || d.Default > d.Max {
			t.Errorf("%s: bad range min=%d max=%d default=%d", d.Key, d.Min, d.Max, d.Default)
		}
		if d.Group == GroupUnknown {
			t.Errorf("%s: no group", d.Key)
		}
	}
}

func TestAllAttrsReturnsCopy(t *testing.T) {
	AllAttrs()[0].Key = "Hacked"
	if Contact.Def().Key != "Contact" {
		t.Fatal("AllAttrs exposed the registry for mutation")
	}
}

func TestAttrByKey(t *testing.T) {
	if d, ok := AttrByKey("Contact"); !ok || d.ID != Contact {
		t.Errorf("AttrByKey(Contact) = %v, %v", d, ok)
	}
	if _, ok := AttrByKey("contact"); ok {
		t.Error("lookup must be case-sensitive")
	}
}

func TestSetClamps(t *testing.T) {
	tests := []struct {
		name string
		id   AttrID
		in   int
		want int
	}{
		{"in range", Contact, 70, 70},
		{"below min", Contact, -5, 1},
		{"above max", Contact, 150, 100},
		{"platoon low", VsLHP, -40, -15},
		{"platoon high", VsRHP, 40, 15},
		{"platoon zero", VsLHP, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var a Attributes
			a.Set(tt.id, tt.in)
			if got := a.Get(tt.id); got != tt.want {
				t.Errorf("Set(%s, %d) then Get = %d, want %d", tt.id, tt.in, got, tt.want)
			}
		})
	}
}

func TestAttributesJSON(t *testing.T) {
	a := DefaultAttributes()
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range AllAttrs() {
		if !strings.Contains(string(b), `"`+d.Key+`":`) {
			t.Errorf("JSON missing key %s", d.Key)
		}
	}

	t.Run("unknown key", func(t *testing.T) {
		var got Attributes
		if err := json.Unmarshal([]byte(`{"Contact":60,"Charisma":99}`), &got); err == nil {
			t.Fatal("want error for unknown key")
		}
	})
	t.Run("missing key gets default", func(t *testing.T) {
		var got Attributes
		if err := json.Unmarshal([]byte(`{"Contact":60}`), &got); err != nil {
			t.Fatal(err)
		}
		if got.Get(Contact) != 60 || got.Get(Power) != 50 || got.Get(VsLHP) != 0 {
			t.Errorf("got Contact=%d Power=%d VsLHP=%d", got.Get(Contact), got.Get(Power), got.Get(VsLHP))
		}
	})
	t.Run("out of range", func(t *testing.T) {
		var got Attributes
		if err := json.Unmarshal([]byte(`{"VsLHP":20}`), &got); err == nil {
			t.Fatal("want error for out-of-range value")
		}
	})
}

package catalog

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCatalog(t *testing.T) {
	c, err := Load("../../tracks")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"go", "postgresql"} {
		found := false
		for _, track := range c.Tracks {
			if track.ID == id {
				found = true
				if len(track.Challenges) != 10 {
					t.Fatalf("%s: expected 10 challenges, got %d", id, len(track.Challenges))
				}
			}
		}
		if !found {
			t.Fatalf("missing track %s", id)
		}
	}
	raw, err := json.Marshal(c.Tracks)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"hone-go:1", "pg_attribute", "func Clamp(n, low, high int) int {"} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("catalog response includes private grading data %q", private)
		}
	}
}

func TestRejectInvalidManifest(t *testing.T) {
	if _, err := load(fstest.MapFS{"go/track.json": {Data: []byte(`{"version":2,"id":"go"}`)}}); err == nil {
		t.Fatal("accepted invalid manifest")
	}
}

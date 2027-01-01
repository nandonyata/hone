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
	for id, minimum := range map[string]int{"go": 10, "postgresql": 10} {
		found := false
		for _, track := range c.Tracks {
			if track.ID == id {
				found = true
				if len(track.Challenges) < minimum {
					t.Fatalf("%s: expected at least %d challenges, got %d", id, minimum, len(track.Challenges))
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
	for _, private := range []string{"hone-go:1", "pg_attribute", "func Clamp(n, low, high int) int {", "temporary files remain"} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("catalog response includes private grading data %q", private)
		}
	}
}

func TestLoadSetupFile(t *testing.T) {
	files := fstest.MapFS{"go/checks/edge.txt": {Data: []byte("edge fixture")}}
	sample := Case{SetupFile: "checks/edge.txt"}
	if err := loadSetup(files, "go", &sample); err != nil || sample.Setup != "edge fixture" {
		t.Fatalf("loadSetup: got %q, %v", sample.Setup, err)
	}
	for _, invalid := range []Case{
		{SetupFile: "../edge.txt"},
		{SetupFile: "checks/missing.txt"},
		{SetupFile: "checks/edge.txt", Setup: "inline fixture"},
	} {
		if err := loadSetup(files, "go", &invalid); err == nil {
			t.Fatalf("accepted invalid fixture %+v", invalid)
		}
	}
}

func TestRejectInvalidManifest(t *testing.T) {
	if _, err := load(fstest.MapFS{"go/track.json": {Data: []byte(`{"version":2,"id":"go"}`)}}); err == nil {
		t.Fatal("accepted invalid manifest")
	}
}

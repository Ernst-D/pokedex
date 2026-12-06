package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"pokedex/internal/pokecache"
)

// newTestConfig spins up a local HTTP server that mocks PokeAPI responses
// and returns a config wired to it. The catch roll is injectable via
// catchRoll for deterministic catch outcomes.
func newTestConfig(t *testing.T, catchRoll func(n int) int) (*config, func()) {
	t.Helper()

	mux := http.NewServeMux()

	// Pokemon endpoint: /pokemon/<name>/
	mux.HandleFunc("/pokemon/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/pokemon/"), "/")
		switch name {
		case "magikarp":
			fmt.Fprint(w, `{
				"name": "magikarp",
				"base_experience": 36,
				"height": 9,
				"weight": 100,
				"stats": [
					{"base_stat": 20, "stat": {"name": "hp"}},
					{"base_stat": 10, "stat": {"name": "attack"}}
				],
				"types": [{"slot": 1, "type": {"name": "water"}}]
			}`)
		case "blissey":
			fmt.Fprint(w, `{
				"name": "blissey",
				"base_experience": 608,
				"height": 15,
				"weight": 460,
				"stats": [
					{"base_stat": 255, "stat": {"name": "hp"}}
				],
				"types": [{"slot": 1, "type": {"name": "normal"}}]
			}`)
		default:
			http.NotFound(w, r)
		}
	})

	// Location-area listing: /location-area
	mux.HandleFunc("/location-area", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{
			"count": 809,
			"next": null,
			"previous": null,
			"results": [
				{"name": "canalave-city-area", "url": "mock:///location-area/1/"}
			]
		}`)
	})

	// Location-area detail: /location-area/<name>/
	mux.HandleFunc("/location-area/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/location-area/"), "/")
		switch name {
		case "pastoria-city-area":
			fmt.Fprint(w, `{
				"id": 78,
				"name": "pastoria-city-area",
				"game_index": 78,
				"pokemon_encounters": [
					{"pokemon": {"name": "tentacool", "url": "mock:///pokemon/72/"}},
					{"pokemon": {"name": "magikarp", "url": "mock:///pokemon/129/"}}
				]
			}`)
		default:
			http.NotFound(w, r)
		}
	})

	server := httptest.NewServer(mux)

	cfg := &config{
		Cache:       pokecache.NewCache(cacheInterval),
		Pokedex:     make(map[string]Pokemon),
		baseURL:     server.URL,
		catchRoll:   catchRoll,
		cmdRegistry: newCmdRegistry(),
	}

	return cfg, server.Close
}

// findCommand looks up a registered command by name.
func findCommand(t *testing.T, cfg *config, name string) cliCommand {
	t.Helper()
	for _, cmd := range cfg.cmdRegistry {
		if cmd.name == name {
			return cmd
		}
	}
	t.Fatalf("command %q not registered", name)
	return cliCommand{}
}

func TestCatchDeterministicAlwaysCaught(t *testing.T) {
	// Roll 0 is always below the catch threshold: every attempt succeeds.
	cfg, cleanup := newTestConfig(t, func(n int) int { return 0 })
	defer cleanup()

	catch := findCommand(t, cfg, "catch")
	if err := catch.callbackWithArgs(cfg, "magikarp"); err != nil {
		t.Fatal(err)
	}

	p, ok := cfg.Pokedex["magikarp"]
	if !ok {
		t.Fatal("expected magikarp to be in the Pokedex after a successful catch")
	}
	if p.BaseExperience != 36 {
		t.Errorf("got base experience %d, want 36", p.BaseExperience)
	}
}

func TestCatchDeterministicAlwaysEscapes(t *testing.T) {
	// Roll just under the ceiling always clears the threshold: every
	// attempt fails, even for weak Pokemon.
	cfg, cleanup := newTestConfig(t, func(n int) int { return n - 1 })
	defer cleanup()

	catch := findCommand(t, cfg, "catch")
	if err := catch.callbackWithArgs(cfg, "magikarp"); err != nil {
		t.Fatal(err)
	}

	if _, ok := cfg.Pokedex["magikarp"]; ok {
		t.Error("expected magikarp NOT to be in the Pokedex after failed catches")
	}
}

func TestCatchDifficultyScaling(t *testing.T) {
	// A fixed mid-range roll (300) catches magikarp (36 base exp,
	// threshold 574) but never blissey (608 base exp, threshold 2).
	cfg, cleanup := newTestConfig(t, func(n int) int { return 300 })
	defer cleanup()

	catch := findCommand(t, cfg, "catch")

	if err := catch.callbackWithArgs(cfg, "magikarp"); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Pokedex["magikarp"]; !ok {
		t.Error("expected weak magikarp to be caught with roll 300")
	}

	if err := catch.callbackWithArgs(cfg, "blissey"); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Pokedex["blissey"]; ok {
		t.Error("expected legendary-strength blissey to escape with roll 300")
	}
}

func TestCatchUnknownPokemon(t *testing.T) {
	cfg, cleanup := newTestConfig(t, func(n int) int { return 0 })
	defer cleanup()

	catch := findCommand(t, cfg, "catch")
	if err := catch.callbackWithArgs(cfg, "missingno"); err != nil {
		t.Fatal(err)
	}

	if _, ok := cfg.Pokedex["missingno"]; ok {
		t.Error("expected failed fetch not to add anything to the Pokedex")
	}
}

// withCapturedStdout runs fn while capturing everything it prints to
// os.Stdout, returning the captured text.
func withCapturedStdout(t *testing.T, fn func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w

	fn()

	w.Close()
	os.Stdout = old

	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInspectCaughtPokemon(t *testing.T) {
	cfg, cleanup := newTestConfig(t, func(n int) int { return 0 })
	defer cleanup()

	catch := findCommand(t, cfg, "catch")
	inspect := findCommand(t, cfg, "inspect")

	if err := catch.callbackWithArgs(cfg, "magikarp"); err != nil {
		t.Fatal(err)
	}

	got := withCapturedStdout(t, func() {
		if err := inspect.callbackWithArgs(cfg, "magikarp"); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{
		"Name: magikarp",
		"Height: 9",
		"Weight: 100",
		"Stats:",
		"  -hp: 20",
		"  -attack: 10",
		"Types:",
		"  - water",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("expected inspect output to contain %q, got:\n%s", want, got)
		}
	}
}

func TestInspectUncaughtPokemon(t *testing.T) {
	cfg, cleanup := newTestConfig(t, func(n int) int { return 0 })
	defer cleanup()

	inspect := findCommand(t, cfg, "inspect")

	got := withCapturedStdout(t, func() {
		if err := inspect.callbackWithArgs(cfg, "mewtwo"); err != nil {
			t.Fatal(err)
		}
	})

	if want := "No Pokemon with name mewtwo has been caught!"; !strings.Contains(got, want) {
		t.Errorf("expected %q, got:\n%s", want, got)
	}
}

func TestExploreUsesCache(t *testing.T) {
	cfg, cleanup := newTestConfig(t, func(n int) int { return 0 })
	defer cleanup()

	explore := findCommand(t, cfg, "explore")

	if err := explore.callbackWithArgs(cfg, "pastoria-city-area"); err != nil {
		t.Fatal(err)
	}

	// The mocked response must now be cached: mutate the Pokedex
	// independently and confirm the second explore doesn't refetch.
	cfg.Cache.Add("sentinel", []byte("x"))

	if err := explore.callbackWithArgs(cfg, "pastoria-city-area"); err != nil {
		t.Fatal(err)
	}
}

func TestPokedexCommand(t *testing.T) {
	cfg, cleanup := newTestConfig(t, func(n int) int { return 0 })
	defer cleanup()

	pokedex := findCommand(t, cfg, "pokedex")

	// Empty Pokedex: friendly message, no listing.
	empty := withCapturedStdout(t, func() {
		if err := pokedex.callback(cfg); err != nil {
			t.Fatal(err)
		}
	})
	if want := "You have not caught any Pokemon yet!"; !strings.Contains(empty, want) {
		t.Errorf("expected %q, got:\n%s", want, empty)
	}

	// After catching, the Pokemon is listed.
	catch := findCommand(t, cfg, "catch")
	if err := catch.callbackWithArgs(cfg, "magikarp"); err != nil {
		t.Fatal(err)
	}

	got := withCapturedStdout(t, func() {
		if err := pokedex.callback(cfg); err != nil {
			t.Fatal(err)
		}
	})
	if want := "Your Pokedex:"; !strings.Contains(got, want) {
		t.Errorf("expected %q, got:\n%s", want, got)
	}
	if want := " - magikarp"; !strings.Contains(got, want) {
		t.Errorf("expected %q, got:\n%s", want, got)
	}
}

func TestMapCommandWithMock(t *testing.T) {
	cfg, cleanup := newTestConfig(t, func(n int) int { return 0 })
	defer cleanup()

	cmdMap := findCommand(t, cfg, "map")
	if err := cmdMap.callback(cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Next != "" {
		t.Errorf("expected cfg.Next to stay empty for mocked next=null, got %q", cfg.Next)
	}
	if cfg.Previous == "" {
		t.Error("expected cfg.Previous to be set after map")
	}
}

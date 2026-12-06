//go:build integration

package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// mockPokeAPI serves canned PokeAPI responses so the CLI subprocess never
// touches the real API. It returns the server and a cleanup function.
func mockPokeAPI(t *testing.T) (*httptest.Server, func()) {
	t.Helper()

	mux := http.NewServeMux()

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
		default:
			http.NotFound(w, r)
		}
	})

	mux.HandleFunc("/location-area", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{
			"count": 1,
			"next": null,
			"previous": null,
			"results": [
				{"name": "canalave-city-area", "url": "mock:///location-area/1/"}
			]
		}`)
	})

	server := httptest.NewServer(mux)
	return server, server.Close
}

// runREPL feeds the given input lines to a CLI subprocess pointed at the
// mock server, and returns everything the CLI printed. catchRoll pins the
// catch outcome: "always_caught" or "always_escapes".
func runREPL(t *testing.T, server *httptest.Server, catchRoll string, input ...string) string {
	t.Helper()

	cmd := exec.Command("go", "run", ".")
	// Own process group so the SIGINT below reaches both the `go run`
	// wrapper and the compiled child binary (go run does not forward
	// signals on its own).
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Bound Wait(): if any grandchild still holds the inherited I/O
	// pipes, Wait returns after WaitDelay instead of hanging forever.
	cmd.WaitDelay = 2 * time.Second

	// Pin the catch roll so catch outcomes are deterministic.
	cmd.Env = append(os.Environ(),
		"POKEAPI_BASE_URL="+server.URL,
		"POKEAPI_CATCH_ROLL="+catchRoll,
	)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	for _, line := range input {
		if _, err := io.WriteString(stdin, line+"\n"); err != nil {
			t.Fatal(err)
		}
	}

	// Give the REPL time to process the input.
	time.Sleep(1500 * time.Millisecond)

	stdin.Close()
	// Negative PID targets the whole process group (go run + child binary).
	syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
	cmd.Wait()

	return out.String()
}

func TestCLIIntegration(t *testing.T) {
	server, cleanup := mockPokeAPI(t)
	defer cleanup()

	output := runREPL(t, server, "always_caught", "well hello", "HELLO")

	if !strings.Contains(output, "Your command was: well") {
		t.Errorf("Expected 'well', got: %s", output)
	}
}

func TestCatchAndInspectIntegration(t *testing.T) {
	server, cleanup := mockPokeAPI(t)
	defer cleanup()

	// With the pinned roll, a single catch attempt is guaranteed to succeed.
	output := runREPL(t, server, "always_caught",
		"catch magikarp",
		"pokedex",
		"inspect magikarp",
		// Never attempted, so it cannot be in the Pokedex.
		"inspect pikachu",
		"exit",
	)

	if !strings.Contains(output, "Throwing a Pokeball at magikarp...") {
		t.Errorf("expected throw message, got: %s", output)
	}
	if !strings.Contains(output, "magikarp was caught!") {
		t.Errorf("expected magikarp to be caught, got: %s", output)
	}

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
		if !strings.Contains(output, want) {
			t.Errorf("expected inspect output to contain %q, got: %s", want, output)
		}
	}

	if !strings.Contains(output, "Your Pokedex:") || !strings.Contains(output, " - magikarp") {
		t.Errorf("expected pokedex listing with magikarp, got: %s", output)
	}

	if !strings.Contains(output, "No Pokemon with name pikachu has been caught!") {
		t.Errorf("expected not-caught message for pikachu, got: %s", output)
	}
}

func TestCatchEscapesIntegration(t *testing.T) {
	server, cleanup := mockPokeAPI(t)
	defer cleanup()

	// Always-escapes roll: nothing may enter the Pokedex. Verify via inspect.
	output := runREPL(t, server, "always_escapes", "catch magikarp", "inspect magikarp", "exit")

	if !strings.Contains(output, "magikarp escaped!") {
		t.Errorf("expected magikarp to escape, got: %s", output)
	}
	if !strings.Contains(output, "No Pokemon with name magikarp has been caught!") {
		t.Errorf("expected not-caught message for magikarp, got: %s", output)
	}
}

func TestInspectUncaughtPokemonIntegration(t *testing.T) {
	server, cleanup := mockPokeAPI(t)
	defer cleanup()

	output := runREPL(t, server, "always_caught", "inspect mewtwo")

	if !strings.Contains(output, "No Pokemon with name mewtwo has been caught!") {
		t.Errorf("expected not-caught message for mewtwo, got: %s", output)
	}
}

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"math/rand/v2"

	"pokedex/internal/pokecache"
)

func main() {
	sigs := make(chan os.Signal, 1)

	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	controlBtn := controlBtnName()

	fmt.Printf("Pokedex CLI started. Press %s+C to exit gracefully.\n", controlBtn)

	done := make(chan bool)
	inputChan := make(chan string)

	scanner := bufio.NewScanner(os.Stdin)

	go func() {
		sig := <-sigs
		fmt.Printf("\n[!] Received signal: %v. Shutting down...\n", sig)
		done <- true
	}()

	go func() {
		for {
			if scanner.Scan() {
				inputChan <- scanner.Text()
			} else {
				// If scanner fails (like on Ctrl+C), close the channel
				close(inputChan)
				return
			}
		}
	}()

	fmt.Print("Pokedex > ")
	cfg := initCfg()

	for {
		// debug only, comment out later
		// cmd := findCommandByName(cfg.cmdRegistry, "map")
		// cmd.callback(cfg)
		// fmt.Print("Pokedex > ")
		select {
		case text, ok := <-inputChan:
			if !ok {
				// stdin reached EOF: shut down gracefully.
				cleanup()
				return
			}

			parsed := strings.Fields(text)
			if len(parsed) == 0 {
				continue
			}

			word := strings.ToLower(strings.Fields(text)[0])

			idx := slices.IndexFunc(cfg.cmdRegistry, func(cmd cliCommand) bool {
				return cmd.name == word
			})

			if idx == -1 {
				fmt.Printf("Your command was: %s. Command doesn't exist.\n", word)
				cmd := findCommandByName(cfg.cmdRegistry, "none")

				cmd.callback(cfg)
				fmt.Print("Pokedex > ")
			} else {
				cmd := cfg.cmdRegistry[idx]

				if cmd.callbackWithArgs != nil {
					cmd.callbackWithArgs(cfg, parsed[1:]...)
				} else {
					cmd.callback(cfg)
				}
				fmt.Print("Pokedex > ")
			}

		case <-done:
			// Handle the shutdown signal
			cleanup()
			return
		}
	}
}

func cleanup() {
	// note: just a mock logs for clean up
	fmt.Println("Cleaning up resources (saving data, closing files)...")
	fmt.Println("Goodbye!")
}

func controlBtnName() string {
	if runtime.GOOS == "darwin" {
		return "Control"
	} else {
		return "Ctrl"
	}
}

func initCfg() *config {
	baseURL := os.Getenv("POKEAPI_BASE_URL")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	// Test hook: POKEAPI_CATCH_ROLL=always_caught|always_escapes pins the
	// catch roll so tests get deterministic outcomes.
	catchRoll := rand.IntN
	switch os.Getenv("POKEAPI_CATCH_ROLL") {
	case "always_caught":
		catchRoll = func(n int) int { return 0 }
	case "always_escapes":
		catchRoll = func(n int) int { return n - 1 }
	}

	cfg := config{
		// One cache for the whole app lifetime; entries live 5 minutes,
		// long enough to navigate between map pages.
		Cache: pokecache.NewCache(cacheInterval),
		// Caught Pokemon, keyed by name.
		Pokedex:   make(map[string]Pokemon),
		baseURL:   baseURL,
		catchRoll: catchRoll,
	}

	cfg.cmdRegistry = newCmdRegistry()

	return &cfg
}

// newCmdRegistry returns all available commands. The callbacks receive
// cfg as a parameter, so the registry can be built before any config
// exists (tests build their own configs).
func newCmdRegistry() []cliCommand {
	return []cliCommand{
		{
			name:        "exit",
			description: "Exit the Pokedex",
			callback:    commandExit,
		}, {
			name:        "help",
			description: "Show help for Pokedex commands",
			callback:    commandHelp,
		},
		{
			name:        "map",
			description: "Make request to Poke API forward",
			callback: func(cfg *config) error {
				fmt.Println("Calling map command...")

				currentUrl := cfg.Next
				previousUrl := cfg.Previous
				if currentUrl == "" {
					currentUrl = cfg.baseURL + "/location-area"
				}

				location := Location{}
				err := getFromPokeAPI(cfg, currentUrl, &location)
				if err != nil {
					log.Fatal(err)
				}

				if previousUrl == "" {
					previousUrl = currentUrl
				}

				cfg.Previous = currentUrl
				cfg.Next = location.Next

				fmt.Println(location.Results)

				return nil
			},
		},
		{
			name:        "mapb",
			description: "Make request to Poke API backward",
			callback: func(cfg *config) error {
				fmt.Println("Calling mapb command...")
				if cfg.Previous == "" {
					fmt.Println("No previous map command detected! Cannot go backward.")
					return nil
				}

				previousUrl := cfg.Previous

				location := Location{}
				err := getFromPokeAPI(cfg, previousUrl, &location)
				if err != nil {
					log.Fatal(err)
				}

				cfg.Next = location.Next
				cfg.Previous = location.Previous

				fmt.Println(location.Results)

				return nil
			},
		},
		{
			name:        "explore",
			description: "Explore a location area. Usage: explore <location-area>",
			callbackWithArgs: func(cfg *config, args ...string) error {
				if len(args) != 1 {
					fmt.Println("usage: explore <location-area>")
					return nil
				}
				areaName := args[0]
				fmt.Printf("Exploring %s...\n", areaName)

				url := cfg.baseURL + "/location-area/" + areaName + "/"

				area := LocationArea{}
				if err := getFromPokeAPI(cfg, url, &area); err != nil {
					fmt.Println(err)
					return nil
				}

				fmt.Println("Found Pokemon:")
				for _, encounter := range area.PokemonEncounters {
					fmt.Printf(" - %s\n", encounter.Pokemon.Name)
				}
				return nil
			},
		},
		{
			name:        "catch",
			description: "Attempt to catch a Pokemon. Usage: catch <pokemon>",
			callbackWithArgs: func(cfg *config, args ...string) error {
				if len(args) != 1 {
					fmt.Println("usage: catch <pokemon>")
					return nil
				}
				pokemonName := args[0]
				fmt.Printf("Throwing a Pokeball at %s...\n", pokemonName)

				url := cfg.baseURL + "/pokemon/" + pokemonName + "/"

				pokemon := Pokemon{}
				if err := getFromPokeAPI(cfg, url, &pokemon); err != nil {
					fmt.Println(err)
					return nil
				}

				// Base experience ranges from ~36 (weak) to ~608 (legendary).
				// Higher base experience shrinks the catch window, so strong
				// Pokemon are harder to catch.
				catchThreshold := maxBaseExperience - pokemon.BaseExperience
				roll := cfg.catchRoll(maxBaseExperience)

				if roll < catchThreshold {
					cfg.Pokedex[pokemon.Name] = pokemon
					fmt.Printf("%s was caught!\n", pokemon.Name)
					fmt.Println("You may now inspect it with the inspect command.")
				} else {
					fmt.Printf("%s escaped!\n", pokemon.Name)
				}
				return nil
			},
		},
		{
			name:        "inspect",
			description: "Show details of a caught Pokemon. Usage: inspect <pokemon>",
			callbackWithArgs: func(cfg *config, args ...string) error {
				if len(args) != 1 {
					fmt.Println("usage: inspect <pokemon>")
					return nil
				}
				pokemonName := args[0]

				pokemon, ok := cfg.Pokedex[pokemonName]
				if !ok {
					fmt.Printf("No Pokemon with name %s has been caught!\n", pokemonName)
					return nil
				}

				fmt.Printf("Name: %s\n", pokemon.Name)
				fmt.Printf("Height: %d\n", pokemon.Height)
				fmt.Printf("Weight: %d\n", pokemon.Weight)
				fmt.Println("Stats:")
				for _, stat := range pokemon.Stats {
					fmt.Printf("  -%s: %d\n", stat.Stat.Name, stat.BaseStat)
				}
				fmt.Println("Types:")
				for _, t := range pokemon.Types {
					fmt.Printf("  - %s\n", t.Type.Name)
				}
				return nil
			},
		},
		{
			name:        "pokedex",
			description: "Show all Pokemon you have caught",
			callback: func(cfg *config) error {
				if len(cfg.Pokedex) == 0 {
					fmt.Println("You have not caught any Pokemon yet!")
					return nil
				}

				fmt.Println("Your Pokedex:")
				for _, pokemon := range cfg.Pokedex {
					fmt.Printf(" - %s\n", pokemon.Name)
				}
				return nil
			},
		},
		{
			name:        "none",
			description: "Fallback for non existing command",
			callback: func(cfg *config) error {
				return nil
			},
		},
		{
			name:        "clear",
			description: "Cleans Pokedex output",
			callback: func(cfg *config) error {
				fmt.Print("\033[H\033[2J")
				return nil
			},
		},
	}
}

func commandExit(cfg *config) error {
	fmt.Println("Closing the Pokedex... Goodbye!")

	os.Exit(0)
	return nil
}

func commandHelp(cfg *config) error {
	fmt.Println("Welcome to the Pokedex!")
	fmt.Printf("List of available commands:\n")

	for _, cmd := range cfg.cmdRegistry {
		fmt.Printf("Name: %s\n", cmd.name)
		fmt.Printf("Description: %s\n", cmd.description)
		fmt.Println()
	}
	return nil
}

func findCommandByName(slice []cliCommand, name string) *cliCommand {
	for _, p := range slice {
		if p.name == name {
			// Return a pointer to the element to indicate success
			// and avoid copying large structs
			return &p
		}
	}
	return nil // Not found
}

type cliCommand struct {
	name        string
	description string
	callback    func(cfg *config) error
	// callbackWithArgs is used by commands that take CLI arguments,
	// e.g. "explore <location-area>". Optional.
	callbackWithArgs func(cfg *config, args ...string) error
}

type config struct {
	cmdRegistry []cliCommand
	Next        string
	Previous    string
	Cache       *pokecache.Cache
	Pokedex     map[string]Pokemon
	// baseURL is the PokeAPI root; tests point it at a mock server.
	baseURL string
	// catchRoll generates the random catch roll. Tests override it for
	// deterministic outcomes; nil means use the real rand.IntN.
	catchRoll func(n int) int
}

const cacheInterval = 5 * time.Minute

// defaultBaseURL is the live PokeAPI base URL. It can be overridden with
// the POKEAPI_BASE_URL environment variable (used by tests that mock
// responses with a local server).
const defaultBaseURL = "https://pokeapi.co/api/v2"

// maxBaseExperience is slightly above the highest base experience in
// PokeAPI (~608, Blissey). Used to normalize the catch roll.
const maxBaseExperience = 610

// getFromPokeAPI fetches and decodes the given URL, serving cached bytes
// on a hit. Bad HTTP responses or invalid JSON return an error and are
// never cached.
func getFromPokeAPI(cfg *config, url string, target any) error {
	// Cache hit: decode the cached bytes without any HTTP request.
	if body, ok := cfg.Cache.Get(url); ok {
		// fmt.Printf("[cache HIT] %s\n", url)
		if err := json.Unmarshal(body, target); err != nil {
			return fmt.Errorf("cached response for %s is invalid: %w", url, err)
		}
		return nil
	}

	// Cache miss: fetch, validate the status, then decode.
	// fmt.Printf("[network fetch] %s\n", url)
	res, err := http.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("pokeapi returned status %d for %s", res.StatusCode, url)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("invalid JSON from %s: %w", url, err)
	}

	// Only reached when both the request and decoding succeeded.
	cfg.Cache.Add(url, body)
	return nil
}

type Location struct {
	Count    int    `json:"count"`
	Next     string `json:"next"`
	Previous string `json:"previous"`
	Results  []LocationResult
}

type LocationResult struct {
	Name string `json:"name"`
	Url  string `json:"url"`
}

type Pokemon struct {
	Name           string `json:"name"`
	Height         int    `json:"height"`
	Weight         int    `json:"weight"`
	BaseExperience int    `json:"base_experience"`
	Stats          []struct {
		BaseStat int `json:"base_stat"`
		Stat     struct {
			Name string `json:"name"`
		} `json:"stat"`
	} `json:"stats"`
	Types []struct {
		Slot int `json:"slot"`
		Type struct {
			Name string `json:"name"`
		} `json:"type"`
	} `json:"types"`
}

type LocationArea struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	GameIndex         int    `json:"game_index"`
	PokemonEncounters []struct {
		Pokemon struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"pokemon"`
		VersionDetails []struct {
			MaxChance float64 `json:"max_chance"`
			Version   struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			} `json:"version"`
		} `json:"version_details"`
	} `json:"pokemon_encounters"`
}

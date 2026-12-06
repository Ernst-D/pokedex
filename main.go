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
		case text := <-inputChan:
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
				// cmd := findCommandByName(cfg.cmdRegistry, "map")

				cmd.callback(cfg)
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
	cfg := config{
		// One cache for the whole app lifetime; entries live 5 minutes,
		// long enough to navigate between map pages.
		Cache: pokecache.NewCache(cacheInterval),
		cmdRegistry: []cliCommand{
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
						currentUrl = "https://pokeapi.co/api/v2/location-area"
					}

					location, err := getFromPokeAPI(cfg, currentUrl)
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

					location, err := getFromPokeAPI(cfg, previousUrl)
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
		},
	}

	return &cfg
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
}

type config struct {
	cmdRegistry []cliCommand
	Next        string
	Previous    string
	Cache       *pokecache.Cache
}

const cacheInterval = 5 * time.Minute

// getFromPokeAPI fetches and decodes the given URL, serving cached bytes
// on a hit. Bad HTTP responses or invalid JSON return an error and are
// never cached.
func getFromPokeAPI(cfg *config, url string) (Location, error) {
	var location Location

	// Cache hit: decode the cached bytes without any HTTP request.
	if body, ok := cfg.Cache.Get(url); ok {
		// fmt.Printf("[cache HIT] %s\n", url)
		if err := json.Unmarshal(body, &location); err != nil {
			return Location{}, fmt.Errorf("cached response for %s is invalid: %w", url, err)
		}
		return location, nil
	}

	// Cache miss: fetch, validate the status, then decode.
	// fmt.Printf("[network fetch] %s\n", url)
	res, err := http.Get(url)
	if err != nil {
		return Location{}, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return Location{}, fmt.Errorf("pokeapi returned status %d for %s", res.StatusCode, url)
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return Location{}, err
	}

	if err := json.Unmarshal(body, &location); err != nil {
		return Location{}, fmt.Errorf("invalid JSON from %s: %w", url, err)
	}

	// Only reached when both the request and decoding succeeded.
	cfg.Cache.Add(url, body)
	return location, nil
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

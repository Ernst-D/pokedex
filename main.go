package main

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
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

	// note: names of the commands
	commands := map[string]cliCommand{
		"exit": {
			name:        "exit",
			description: "Exit the Pokedex",
			callback:    commandExit,
		},
		"help": {
			name:        "help",
			description: "Show help for Pokedex commands",
			callback:    commandHelp,
		},
	}

	fmt.Print("Pokedex > ")

	for {
		select {
		case text := <-inputChan:
			parsed := strings.Fields(text)
			if len(parsed) == 0 {
				continue
			}

			word := strings.ToLower(strings.Fields(text)[0])

			val, ok := commands[word]
			if ok {
				cfg := config{
					cmdRegistry: []cliCommand{{
						name:        "exit",
						description: "Exit the Pokedex",
						callback:    commandExit,
					}, {
						name:        "help",
						description: "Show help for Pokedex commands",
						callback:    commandHelp,
					}},
				}
				val.callback(&cfg)
				fmt.Print("Pokedex > ")
			} else {
				fmt.Printf("Your command was: %s\n", word)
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

func commandExit(cfg *config) error {
	fmt.Println("Closing the Pokedex... Goodbye!")

	os.Exit(0)
	return nil
}

func commandHelp(cfg *config) error {
	fmt.Println("Welcome to the Pokedex!")
	fmt.Println("List of available commands:\n")

	for _, cmd := range cfg.cmdRegistry {
		fmt.Printf("Name: %s\n", cmd.name)
		fmt.Printf("Description: %s\n", cmd.description)
		fmt.Println()
	}
	return nil
}

type cliCommand struct {
	name        string
	description string
	callback    func(cfg *config) error
}

type config struct {
	cmdRegistry []cliCommand
}

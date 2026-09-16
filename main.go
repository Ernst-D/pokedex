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

	go func() {
		sig := <-sigs
		fmt.Printf("\n[!] Received signal: %v. Shutting down...\n", sig)
		done <- true
	}()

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

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("Pokedex > ")
		if scanner.Scan() {
			word := strings.ToLower(strings.Fields(scanner.Text())[0])

			val, ok := commands[word]
			if ok {
				val.callback()
			} else {
				fmt.Printf("Your command was: %s\n", word)
			}

			select {
			case <-done:
				cleanup()
				return // Exit the main function
			default:
				fmt.Println("select default")
				// Continue to next iteration
			}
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
		return "Cmd"
	} else {
		return "Ctrl"
	}
}

func commandExit() error {
	fmt.Println("Closing the Pokedex... Goodbye!")

	os.Exit(0)
	return nil
}

func commandHelp() error {
	fmt.Println("Welcome to the Pokedex!")
	return nil
}

type cliCommand struct {
	name        string
	description string
	callback    func() error
}

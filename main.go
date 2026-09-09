package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("Pokedex > ")
		if scanner.Scan() {
			word := strings.ToLower(strings.Fields(scanner.Text())[0])

			fmt.Printf("Your command was: %s\n", word)
		}
	}
}

//go:build integration

package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCLIIntegration(t *testing.T) {
	// This assumes you have already run 'go build -o pokedex'
	// Or you can use 'go run .' but it is slower
	cmd := exec.Command("go", "run", ".")

	// Simulate typing "hello world" and then closing input (EOF)
	// We use a pipe to write to the command's stdin
	stdin, _ := cmd.StdinPipe()

	// Capture stdout
	var out bytes.Buffer
	cmd.Stdout = &out

	err := cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	// Write input to the process
	io.WriteString(stdin, "well hello\n")
	io.WriteString(stdin, "HELLO\n")
	stdin.Close() // Closing stdin tells the program the input is finished

	cmd.Process.Signal(os.Interrupt)

	// cmd.Wait()

	// Check output
	output := out.String()
	if !strings.Contains(output, "Your command was: well") {
		t.Errorf("Expected 'well', got: %s", output)
	}
}

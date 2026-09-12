//go:build integration

package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCLIIntegration(t *testing.T) {
	cmd := exec.Command("go", "run", ".")

	stdin, _ := cmd.StdinPipe()

	// Capture stdout
	var out bytes.Buffer
	cmd.Stdout = &out

	err := cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	io.WriteString(stdin, "well hello\n")
	io.WriteString(stdin, "HELLO\n")

	time.Sleep(300 * time.Millisecond)

	stdin.Close()

	cmd.Process.Signal(os.Interrupt)

	output := out.String()
	if !strings.Contains(output, "Your command was: well") {
		t.Errorf("Expected 'well', got: %s", output)
	}
}

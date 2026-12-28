package main

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestCommandDrainsOutput(t *testing.T) {
	t.Parallel()

	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("requires sh")
	}

	// Produce more than a scanner buffer on each stream so that some
	// output can still be waiting in the pipes when the process exits.
	const lines = 3000

	cmd := Command{
		Cmd:  sh,
		Args: []string{"-c", `printf '%s' "$1"; printf '%s' "$1" >&2`, "sh", strings.Repeat("x\n", lines)},
	}
	out := make(chan Status)
	done := make(chan error, 1)

	go func() {
		done <- cmd.Run(context.Background(), out)
		close(out)
	}()

	var stdout, stderr int

	for s := range out {
		if s.Error {
			stderr++
		} else {
			stdout++
		}
	}

	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if stdout != lines || stderr != lines {
		t.Fatalf("got %d stdout and %d stderr lines, want %d each", stdout, stderr, lines)
	}
}

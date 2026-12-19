package checkkit

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// busyWaits are the pauses between tries to start a busy file, about 2s in
// all. A child forked mid-write holds the file until it execs (Go issue 22315).
var busyWaits = []time.Duration{
	10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond,
	200 * time.Millisecond, 400 * time.Millisecond, 600 * time.Millisecond, 600 * time.Millisecond,
}

// Start starts the command build makes, and a fresh one after each pause
// while its file is busy. It returns the last command and start error.
func Start(build func() *exec.Cmd) (*exec.Cmd, error) {
	cmd := build()
	err := cmd.Start()
	for i, wait := range busyWaits {
		if !errors.Is(err, syscall.ETXTBSY) {
			return cmd, err
		}
		if i == 0 {
			fmt.Fprintf(os.Stderr, "fitness: %s is busy, so it tries the start again for up to %s\n", cmd.Path, busyTotal())
		}
		time.Sleep(wait)
		cmd = build()
		err = cmd.Start()
	}
	return cmd, err
}

// Run starts the command build makes as Start does and waits for it to end.
func Run(build func() *exec.Cmd) error {
	cmd, err := Start(build)
	if err != nil {
		return err
	}
	return cmd.Wait()
}

// busyTotal is how long Start waits for a busy file in all.
func busyTotal() time.Duration {
	var total time.Duration
	for _, wait := range busyWaits {
		total += wait
	}
	return total
}

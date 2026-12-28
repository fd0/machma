package main

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"sync"
)

// Command collects all information of one invocation of a command.
type Command struct {
	Cmd  string
	Args []string

	ID  int
	Tag string
}

// Run executes the command.
func (c *Command) Run(ctx context.Context, outCh chan<- Status) error {
	cmd := exec.Command(c.Cmd, c.Args...) //nolint:gosec

	// make sure the new process and all children get a new process group ID
	createProcessGroup(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan struct{})
	stopped := make(chan struct{})

	go func() {
		defer close(stopped)

		select {
		case <-ctx.Done():
			_ = killProcessGroup(cmd)
		case <-done:
		}
	}()

	var wg sync.WaitGroup

	wg.Add(1)
	go c.tagLines(&wg, false, stdout, outCh) //nolint:wsl

	wg.Add(1)
	go c.tagLines(&wg, true, stderr, outCh) //nolint:wsl

	// Wait closes both pipes, so finish reading them first.
	wg.Wait()

	err = cmd.Wait()
	close(done)
	<-stopped

	return err
}

func (c *Command) tagLines(wg *sync.WaitGroup, isError bool, input io.Reader, out chan<- Status) {
	defer wg.Done()

	sc := bufio.NewScanner(input)
	for sc.Scan() {
		out <- Status{
			Error:   isError,
			Tag:     c.Tag,
			ID:      c.ID,
			Message: sc.Text(),
		}
	}
}

func worker(wg *sync.WaitGroup, in <-chan *Command, outCh chan<- Status) {
	defer wg.Done()

	for cmd := range in {
		outCh <- Status{
			Tag:   cmd.Tag,
			ID:    cmd.ID,
			Start: true,
		}

		ctx := context.Background()

		var cancel context.CancelFunc

		if opts.workerTimeout > 0 {
			ctx, cancel = context.WithTimeout(context.Background(), opts.workerTimeout)
		}

		err := cmd.Run(ctx, outCh)
		finalStatus := Status{
			Tag:  cmd.Tag,
			ID:   cmd.ID,
			Done: true,
		}

		if err != nil {
			finalStatus.Error = true
			finalStatus.Message = err.Error()
		}

		outCh <- finalStatus

		if cancel != nil {
			cancel()
		}
	}
}

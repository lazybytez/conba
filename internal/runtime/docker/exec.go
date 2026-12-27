package docker

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"

	"github.com/lazybytez/conba/internal/runtime"
	"github.com/lazybytez/conba/internal/support/tail"
	"github.com/lazybytez/conba/internal/telemetry"
)

// stderrTailCap bounds the stderr captured from an exec. A chatty failing
// command must not be able to grow the error message without limit, so only
// the most recent bytes are retained for diagnostics.
const stderrTailCap = 4 * 1024

// errExecNonZeroExit is the sentinel returned when an in-container command
// exits non-zero. Callers match it with errors.Is to abort dependent work.
var errExecNonZeroExit = errors.New("exec command exited non-zero")

// errStdin marks a failure to pass stdin to the in-container command.
var errStdin = errors.New("pass stdin to exec")

// Compile-time assertion that *Client satisfies the capability interface.
var _ runtime.CommandExecer = (*Client)(nil)

// Exec runs cmd inside the named container using the Docker Engine exec API.
// cmd is passed to the daemon as a discrete argument vector, so no outer shell
// interprets it and no argument injection is possible at this layer. stdin and
// stdout are attached only when non-nil; stderr is always captured into a
// bounded tail used for diagnostics. A non-zero exit code yields a non-nil
// error wrapping errExecNonZeroExit.
func (c *Client) Exec(
	ctx context.Context,
	container string,
	cmd []string,
	stdin io.Reader,
	stdout io.Writer,
) (err error) {
	ctx, endSpan := telemetry.StartSpan(
		ctx, "exec in container", telemetry.KeyContainer.String(container))
	defer func() { endSpan(err) }()

	execID, err := c.createExec(ctx, container, cmd, stdin, stdout)
	if err != nil {
		return err
	}

	stderrTail, runErr := c.runExec(ctx, execID, stdin, stdout)
	if runErr != nil && !errors.Is(runErr, errStdin) {
		return runErr
	}

	inspect, err := c.docker.ExecInspect(ctx, execID, client.ExecInspectOptions{})
	if err != nil {
		return fmt.Errorf("inspect exec in container %q: %w", container, err)
	}

	err = execExitError(inspect.ExitCode, stderrTail)
	if err != nil {
		return err
	}

	return runErr
}

// createExec issues the exec-create call and returns the resulting exec ID.
func (c *Client) createExec(
	ctx context.Context,
	containerName string,
	cmd []string,
	stdin io.Reader,
	stdout io.Writer,
) (string, error) {
	resp, err := c.docker.ExecCreate(ctx, containerName, client.ExecCreateOptions{
		User:         "",
		Privileged:   false,
		TTY:          false,
		ConsoleSize:  client.ConsoleSize{Height: 0, Width: 0},
		AttachStdin:  stdin != nil,
		AttachStderr: true,
		AttachStdout: stdout != nil,
		DetachKeys:   "",
		Env:          nil,
		WorkingDir:   "",
		Cmd:          cmd,
	})
	if err != nil {
		return "", fmt.Errorf("create exec in container %q: %w", containerName, err)
	}

	return resp.ID, nil
}

// runExec attaches to the exec stream, pumps stdin when provided, demultiplexes
// stdout/stderr, and returns the bounded stderr tail. A stdin error is returned
// together with the tail, because a command that exits early causes one too.
func (c *Client) runExec(
	ctx context.Context,
	execID string,
	stdin io.Reader,
	stdout io.Writer,
) ([]byte, error) {
	resp, err := c.docker.ExecAttach(ctx, execID, client.ExecAttachOptions{
		TTY:         false,
		ConsoleSize: client.ConsoleSize{Height: 0, Width: 0},
	})
	if err != nil {
		return nil, fmt.Errorf("attach to exec: %w", err)
	}
	defer resp.Close()

	// Reads from the attached stream ignore ctx.
	stop := context.AfterFunc(ctx, resp.Close)
	defer stop()

	stdinErrCh := pumpStdin(execStdin{attach: &resp.HijackedResponse}, stdin)

	stdoutTarget := io.Discard
	if stdout != nil {
		stdoutTarget = stdout
	}

	stderrTail := tail.NewBuffer(stderrTailCap)

	_, err = stdcopy.StdCopy(stdoutTarget, stderrTail, resp.Reader)

	if ctx.Err() != nil {
		return nil, fmt.Errorf("exec interrupted: %w", ctx.Err())
	}

	if err != nil {
		return nil, fmt.Errorf("read exec output stream: %w", err)
	}

	err = <-stdinErrCh
	if err != nil {
		return stderrTail.Bytes(), fmt.Errorf("%w: %w", errStdin, err)
	}

	return stderrTail.Bytes(), nil
}

// stdinWriter is the writable half of an attached exec session that pumpStdin
// needs: a writer for the command's stdin and a half-close to signal
// end-of-input. Defining it locally keeps the helper testable and the
// dependency on the Docker SDK narrow.
type stdinWriter interface {
	io.Writer
	CloseWrite() error
}

// execStdin adapts a Docker exec attachment to stdinWriter. ExecAttach
// returns a client.HijackedResponse: the daemon "hijacks" the HTTP connection
// and hands back a raw bidirectional stream. conba writes the command's stdin
// to that stream's Conn and half-closes the write side with CloseWrite, leaving
// stdout/stderr open so any remaining output still drains.
type execStdin struct {
	attach *client.HijackedResponse
}

func (s execStdin) Write(p []byte) (int, error) {
	n, err := s.attach.Conn.Write(p)
	if err != nil {
		return n, fmt.Errorf("write to exec stdin: %w", err)
	}

	return n, nil
}

func (s execStdin) CloseWrite() error {
	err := s.attach.CloseWrite()
	if err != nil {
		return fmt.Errorf("half-close exec stdin: %w", err)
	}

	return nil
}

// pumpStdin copies stdin into the exec stream in a goroutine and reports any
// copy error on the returned channel. When stdin is nil the channel yields a
// single nil. The goroutine has a clear owner: the channel is read exactly
// once by runExec after StdCopy returns.
func pumpStdin(stream stdinWriter, stdin io.Reader) <-chan error {
	errCh := make(chan error, 1)

	if stdin == nil {
		errCh <- nil

		return errCh
	}

	go func() {
		_, copyErr := io.Copy(stream, stdin)

		closeErr := stream.CloseWrite()

		if copyErr != nil {
			errCh <- fmt.Errorf("copy stdin to exec: %w", copyErr)

			return
		}

		if closeErr != nil {
			errCh <- fmt.Errorf("close exec stdin: %w", closeErr)

			return
		}

		errCh <- nil
	}()

	return errCh
}

// execExitError maps an exec exit code to an error. Exit 0 returns nil; any
// other code returns a non-nil error wrapping errExecNonZeroExit and including
// the bounded stderr tail for diagnostics.
func execExitError(exitCode int, stderrTail []byte) error {
	if exitCode == 0 {
		return nil
	}

	if len(stderrTail) == 0 {
		return fmt.Errorf("%w: exit code %d", errExecNonZeroExit, exitCode)
	}

	return fmt.Errorf(
		"%w: exit code %d: %s",
		errExecNonZeroExit,
		exitCode,
		stderrTail,
	)
}

package restic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/support/tail"
	"github.com/lazybytez/conba/internal/telemetry"
	"go.uber.org/zap"
)

// ErrResticFailed indicates a restic subprocess exited with a non-zero status.
var ErrResticFailed = errors.New("restic command failed")

// interruptGrace is how long restic may take to clean up after an interrupt.
const interruptGrace = 10 * time.Second

// Client wraps restic CLI invocations as subprocess calls.
type Client struct {
	binary      string
	env         []string
	lockTimeout time.Duration
	host        string
	logger      *zap.Logger
}

// New creates a restic client from the given configuration and logger.
// It returns an error if the configuration is missing required fields.
func New(cfg config.ResticConfig, logger *zap.Logger) (*Client, error) {
	err := cfg.Validate()
	if err != nil {
		return nil, fmt.Errorf("invalid restic config: %w", err)
	}

	return &Client{
		binary:      cfg.Binary,
		env:         BuildEnv(cfg, os.Environ()),
		lockTimeout: cfg.LockTimeout,
		host:        "",
		logger:      logger,
	}, nil
}

// ForHost returns a copy of the client whose backups belong to host. restic uses
// the name of the system otherwise.
func (c *Client) ForHost(host string) *Client {
	client := *c
	client.host = host

	return &client
}

// command prepares a restic call. Cancelling ctx interrupts restic, so that it
// can remove its lock, and kills it after interruptGrace.
func (c *Client) command(ctx context.Context, args []string) *exec.Cmd {
	//nolint:gosec // binary path from operator config, not user input
	cmd := exec.CommandContext(ctx, c.binary, args...)
	cmd.Env = c.env
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = interruptGrace

	return cmd
}

// run executes restic with the given argv and no stdin, returning its stdout.
func (c *Client) run(ctx context.Context, args []string) ([]byte, error) {
	return c.runWithStdin(ctx, args, nil)
}

// runWithStdin runs restic with the given argv, attaching stdin (nil for none)
// as the subprocess standard input, and returns its stdout. A non-zero exit is
// classified as ErrResticFailed, with restic's stderr logged and included in
// the error.
func (c *Client) runWithStdin(ctx context.Context, args []string, stdin io.Reader) ([]byte, error) {
	var stdout bytes.Buffer

	err := c.execute(ctx, args, stdin, &stdout)
	if err != nil {
		return nil, err
	}

	return stdout.Bytes(), nil
}

// runStreaming executes restic with the given argv and streams its stdout
// directly into the supplied writer.
func (c *Client) runStreaming(ctx context.Context, args []string, stdout io.Writer) error {
	return c.execute(ctx, args, nil, stdout)
}

func (c *Client) execute(
	ctx context.Context, args []string, stdin io.Reader, stdout io.Writer,
) (err error) {
	ctx, endSpan := telemetry.StartSpan(ctx, "restic "+args[0])
	defer func() { endSpan(err) }()

	stderr := tail.NewBuffer(maxStderrCapture)

	cmd := c.command(ctx, append(BuildLockArgs(c.lockTimeout), args...))
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err = cmd.Run()
	if err == nil {
		c.logger.Debug("restic command completed", zap.String("command", args[0]))

		return nil
	}

	exitErr, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return fmt.Errorf("executing restic %s: %w", args[0], err)
	}

	text := sanitizeStderr(stderr.Bytes(), stderr.Truncated())
	c.logger.Debug("restic stderr", zap.String("stderr", text), zap.String("command", args[0]))

	return &commandError{command: args[0], exitCode: exitErr.ExitCode(), stderr: text}
}

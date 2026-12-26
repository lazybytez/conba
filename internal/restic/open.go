package restic

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"time"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/support/precondition"
	"go.uber.org/zap"
)

// MinimumVersion is the oldest restic that has every option conba uses.
const MinimumVersion = "0.17.0"

// versionTimeout bounds the version check before a command.
const versionTimeout = 10 * time.Second

var (
	// ErrResticTooOld indicates a restic below MinimumVersion.
	ErrResticTooOld = precondition.New("restic is too old")

	// ErrResticNotFound indicates that there is no restic binary.
	ErrResticNotFound = precondition.New("restic not found")
)

// Open creates a client like New and checks that its restic is usable.
func Open(ctx context.Context, cfg config.ResticConfig, logger *zap.Logger) (*Client, error) {
	client, err := New(cfg, logger)
	if err != nil {
		return nil, err
	}

	err = client.checkVersion(ctx)
	if err != nil {
		return nil, err
	}

	return client, nil
}

// checkVersion reports an error when restic is missing, cannot be run or is
// older than MinimumVersion. A version that cannot be read is accepted, because
// the binary may be a wrapper around restic.
func (c *Client) checkVersion(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()

	version, err := readVersion(c.command(ctx, []string{"version"}))

	switch {
	case errors.Is(err, ErrResticVersionParse):
		c.logger.Warn("restic version is unknown", zap.Error(err))

		return nil
	case IsNotFound(err):
		return fmt.Errorf(
			"%w: %q, install restic or set restic.binary in the config",
			ErrResticNotFound,
			c.binary,
		)
	case err != nil:
		return fmt.Errorf("check restic: %w", err)
	}

	c.logger.Debug("using restic", zap.String("version", version), zap.String("binary", c.binary))

	if IsTooOld(version) {
		return fmt.Errorf(
			"%w: %q is version %s, conba needs %s or newer",
			ErrResticTooOld, c.binary, version, MinimumVersion)
	}

	return nil
}

// IsNotFound reports whether err means that there is no restic binary: an
// unresolvable name, or a path with nothing behind it. Permission denials,
// non-zero exits and timeouts all come from a binary that is there.
func IsNotFound(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
}

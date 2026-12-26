package restic

import (
	"context"
	"errors"
	"fmt"
)

// Init initialises the restic repository. If the repository is already
// initialised the call is treated as a no-op and nil is returned.
func (c *Client) Init(ctx context.Context) error {
	_, err := c.run(ctx, BuildInitArgs())
	if err == nil {
		return nil
	}

	if errors.Is(err, ErrRepoAlreadyInitialized) {
		return nil
	}

	return fmt.Errorf("restic init: %w", err)
}

// Exists reports whether the repository is initialized. It neither changes nor
// locks the repository.
func (c *Client) Exists(ctx context.Context) (bool, error) {
	_, err := c.run(ctx, BuildCatConfigArgs())
	if errors.Is(err, ErrRepoNotInitialized) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("restic cat config: %w", err)
	}

	return true, nil
}

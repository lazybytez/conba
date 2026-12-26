package restic

import (
	"context"
	"fmt"
)

// ForgetOptions controls non-policy aspects of a forget call.
type ForgetOptions struct {
	Prune  bool
	DryRun bool
}

// Forget removes old snapshots according to the given retention policy and tags.
// When opts.Prune is true the underlying restic invocation also reclaims disk
// space; when opts.DryRun is true restic reports what would be forgotten without
// applying changes.
func (c *Client) Forget(
	ctx context.Context,
	tags []string,
	policy ForgetPolicy,
	opts ForgetOptions,
) error {
	_, err := c.run(ctx, BuildForgetArgs(tags, policy, opts))
	if err != nil {
		return fmt.Errorf("restic forget: %w", err)
	}

	return nil
}

// Prune removes data that no snapshot references anymore from the repository.
func (c *Client) Prune(ctx context.Context) error {
	_, err := c.run(ctx, BuildPruneArgs())
	if err != nil {
		return fmt.Errorf("restic prune: %w", err)
	}

	return nil
}

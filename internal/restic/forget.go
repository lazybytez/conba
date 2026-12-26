package restic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"go.uber.org/zap"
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
) (ForgetSummary, error) {
	output, err := c.run(ctx, BuildForgetArgs(tags, policy, opts))
	if err != nil {
		return ForgetSummary{}, fmt.Errorf("restic forget: %w", err)
	}

	summary, err := parseForgetSummary(output)
	if err != nil {
		c.logger.Warn("forget summary is unreadable", zap.Error(err))
	}

	return summary, nil
}

// Prune removes data that no snapshot references anymore from the repository.
func (c *Client) Prune(ctx context.Context) error {
	_, err := c.run(ctx, BuildPruneArgs())
	if err != nil {
		return fmt.Errorf("restic prune: %w", err)
	}

	return nil
}

// parseForgetSummary reads the first JSON value in output. With --prune, text
// follows it. Without a matching snapshot, output can be empty.
func parseForgetSummary(output []byte) (ForgetSummary, error) {
	var groups []struct {
		Keep   []json.RawMessage `json:"keep"`
		Remove []json.RawMessage `json:"remove"`
	}

	err := json.NewDecoder(bytes.NewReader(output)).Decode(&groups)
	if err != nil && !errors.Is(err, io.EOF) {
		return ForgetSummary{}, fmt.Errorf("parse forget summary: %w", err)
	}

	var summary ForgetSummary
	for _, group := range groups {
		summary.Kept += len(group.Keep)
		summary.Removed += len(group.Remove)
	}

	return summary, nil
}

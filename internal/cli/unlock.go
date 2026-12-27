package cli

import (
	"fmt"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/logging"
	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/spf13/cobra"
)

// NewUnlockCommand creates the unlock subcommand that removes
// stale locks from the restic repository.
func NewUnlockCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "unlock",
		Short: "Remove stale locks from the restic repository",
		RunE:  runUnlock,
	}
}

func runUnlock(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	cfg := config.FromContext(ctx)
	logger := logging.FromContext(ctx)

	if cfg == nil {
		return errMissingConfig
	}

	client, err := restic.Open(cmd.Context(), cfg.Restic, logger)
	if err != nil {
		return fmt.Errorf("create restic client: %w", err)
	}

	err = client.Unlock(ctx)
	if err != nil {
		return fmt.Errorf("unlock repository: %w", err)
	}

	report.FromContext(ctx).Emit(report.Event{
		Level:   report.LevelInfo,
		Style:   report.StyleSuccess,
		Name:    "unlock.done",
		Message: "Repository unlocked.",
	})

	return nil
}

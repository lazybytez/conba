package cli

import (
	"context"
	"fmt"

	"github.com/lazybytez/conba/internal/backup"
	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/filter"
	"github.com/lazybytez/conba/internal/forget"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/lazybytez/conba/internal/support/precondition"
	"go.uber.org/zap"
)

var errMissingConfig = precondition.New("config not available in context")

// discoverFiltered connects to the container runtime and returns the targets
// that pass the configured filter. The runtime stays open, because the backup
// runs commands through it, until the caller runs the returned cleanup func.
func discoverFiltered(
	ctx context.Context,
	cfg *config.Config,
	logger *zap.Logger,
) ([]discovery.Target, containerRuntime, func(), error) {
	runtimeClient, cleanup, err := connectRuntime(ctx, cfg, logger)
	if err != nil {
		return nil, containerRuntime{}, nil, err
	}

	targets, err := discovery.Discover(ctx, runtimeClient)
	if err != nil {
		cleanup()

		return nil, containerRuntime{}, nil, fmt.Errorf("discover volumes: %w", err)
	}

	return filter.Apply(targets, cfg.Discovery).Included, runtimeClient, cleanup, nil
}

// buildForgetOptions assembles the forget.Options literal shared by the
// run and forget commands.
func buildForgetOptions(
	cfg *config.Config, hostname string, allHosts, dryRun bool, prune func(context.Context) error,
) forget.Options {
	return forget.Options{
		Hostname: hostname,
		AllHosts: allHosts,
		DryRun:   dryRun,
		Prune:    prune,
		Streams:  cfg.PreBackupCommands.Enabled,
	}
}

// buildBackupOptions assembles the backup.Options literal shared by the
// backup and run commands. The runtime executes the pre-backup commands
// and must stay open during backup.Run.
func buildBackupOptions(
	client *restic.Client,
	runtimeClient containerRuntime,
	cfg *config.Config,
) backup.Options {
	client = client.ForHost(cfg.Hostname)

	return backup.Options{
		BackupFn:         client.Backup,
		StreamFn:         client.BackupFromStdin,
		Execer:           runtimeClient,
		PreBackupEnabled: cfg.PreBackupCommands.Enabled,
		Hostname:         cfg.Hostname,
	}
}

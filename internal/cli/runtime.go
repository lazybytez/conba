package cli

import (
	"context"
	"fmt"

	"github.com/lazybytez/conba/internal/config"
	"github.com/lazybytez/conba/internal/runtime"
	"github.com/lazybytez/conba/internal/runtime/docker"
	"go.uber.org/zap"
)

// containerRuntime is a connected container runtime. Only connectRuntime knows
// which implementation is behind it.
type containerRuntime struct {
	runtime.Runtime
	runtime.CommandExecer
}

// connectRuntime connects to the configured container runtime. The returned
// func closes the connection and logs an error, so that callers can defer it.
func connectRuntime(
	ctx context.Context,
	cfg *config.Config,
	logger *zap.Logger,
) (containerRuntime, func(), error) {
	logger.Debug("connecting to docker",
		zap.String("host", cfg.Runtime.Docker.Host))

	client, err := docker.New(ctx, cfg.Runtime.Docker.Host)
	if err != nil {
		return containerRuntime{}, nil, fmt.Errorf("connect to docker: %w", err)
	}

	cleanup := func() {
		closeErr := client.Close()
		if closeErr != nil {
			logger.Warn("failed to close docker client",
				zap.Error(closeErr))
		}
	}

	return containerRuntime{Runtime: client, CommandExecer: client}, cleanup, nil
}

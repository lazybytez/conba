package docker

import "github.com/moby/moby/api/types/container"

// Exported aliases for unexported functions, used by tests in docker_test package.
var (
	ContainerName = containerName
	MapMounts     = mapMounts
	ExecExitError = execExitError

	ErrExecNonZeroExit = errExecNonZeroExit
)

// MountPoint re-exports the Docker type for test convenience.
type MountPoint = container.MountPoint

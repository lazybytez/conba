// Package runtime defines the interface and types for container runtime
// operations used by conba to discover and inspect running containers.
package runtime

import (
	"context"
	"io"
)

// ContainerInfo holds metadata about a running container.
type ContainerInfo struct {
	ID     string
	Name   string
	Labels map[string]string
	Mounts []MountInfo
}

// Supported mount types.
const (
	MountTypeVolume = "volume"
	MountTypeBind   = "bind"
	MountTypeTmpfs  = "tmpfs"
)

// MountInfo describes a single mount point on a container.
type MountInfo struct {
	Type        string
	Name        string // volume name or bind source path
	Source      string // host filesystem path
	Destination string // container mount path
	ReadOnly    bool
	// Network names the network storage that a volume is on, for example "nfs".
	// It is empty for a local volume.
	Network string
}

// SkipReason tells why the mount is not backed up although it is selected. It is
// empty when there is no reason.
func (m MountInfo) SkipReason() string {
	if m.Network == "" {
		return ""
	}

	return "on network storage (" + m.Network + ")"
}

// Runtime abstracts container runtime operations.
type Runtime interface {
	// ListContainers returns metadata for all currently running containers.
	ListContainers(ctx context.Context) ([]ContainerInfo, error)

	// Close releases any resources held by the runtime client.
	Close() error
}

// CommandExecer runs a command inside a running container, optionally
// attaching stdin and/or stdout. A nil stdin or stdout means that stream
// is not attached. Implementations MUST return a non-nil error when the
// container command exits non-zero, so callers can abort dependent work
// (for example, a restic snapshot) instead of capturing partial output.
type CommandExecer interface {
	Exec(
		ctx context.Context,
		container string,
		cmd []string,
		stdin io.Reader,
		stdout io.Writer,
	) error
}

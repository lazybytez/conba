package docker

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	"github.com/lazybytez/conba/internal/runtime"
)

const localDriver = "local"

// networkVolumes returns the volumes on network storage by name, with the kind
// of storage. Docker is only asked when a container has a volume.
func (c *Client) networkVolumes(
	ctx context.Context, containers []container.Summary,
) (map[string]string, error) {
	if !slices.ContainsFunc(containers, hasVolume) {
		return map[string]string{}, nil
	}

	volumes, err := c.docker.VolumeList(ctx, client.VolumeListOptions{Filters: nil})
	if err != nil {
		return nil, fmt.Errorf("list docker volumes: %w", err)
	}

	networks := make(map[string]string)

	for _, item := range volumes.Items {
		if network := networkOf(item); network != "" {
			networks[item.Name] = network
		}
	}

	return networks, nil
}

func hasVolume(ctr container.Summary) bool {
	return slices.ContainsFunc(ctr.Mounts, func(mount container.MountPoint) bool {
		return mount.Type == runtime.MountTypeVolume
	})
}

// networkOf returns the network file system or the driver of a volume, or an
// empty string for a local volume. The local driver can also mount a network
// file system. Other drivers count as network storage.
func networkOf(item volume.Volume) string {
	if item.Driver != localDriver {
		return item.Driver
	}

	fileSystem := strings.ToLower(item.Options["type"])

	switch {
	case strings.HasPrefix(fileSystem, "nfs"),
		strings.HasPrefix(fileSystem, "smb"),
		strings.HasPrefix(fileSystem, "fuse."),
		slices.Contains([]string{"cifs", "ceph", "glusterfs", "9p"}, fileSystem):
		return fileSystem
	default:
		return ""
	}
}

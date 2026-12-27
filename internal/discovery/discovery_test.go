package discovery_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/lazybytez/conba/internal/discovery"
	"github.com/lazybytez/conba/internal/runtime"
)

type mockRuntime struct {
	containers []runtime.ContainerInfo
	err        error
}

func (m *mockRuntime) ListContainers(_ context.Context) ([]runtime.ContainerInfo, error) {
	return m.containers, m.err
}

func (m *mockRuntime) Close() error { return nil }

var errConnectionRefused = errors.New("connection refused")

func TestDiscover_ExpandsMounts(t *testing.T) {
	t.Parallel()

	mock := &mockRuntime{
		containers: []runtime.ContainerInfo{
			{
				ID:     "c1",
				Name:   "app",
				Labels: nil,
				Mounts: []runtime.MountInfo{
					{
						Type:        runtime.MountTypeVolume,
						Name:        "data",
						Source:      "",
						Destination: "/data",
						ReadOnly:    false,
						Network:     "",
					},
					{
						Type:        runtime.MountTypeVolume,
						Name:        "logs",
						Source:      "",
						Destination: "/logs",
						ReadOnly:    false,
						Network:     "",
					},
				},
			},
		},
		err: nil,
	}

	targets, err := discovery.Discover(context.Background(), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(targets) != 2 {
		t.Fatalf("want 2 targets, got %d", len(targets))
	}

	if targets[0].Mount.Destination != "/data" {
		t.Errorf("want /data, got %s", targets[0].Mount.Destination)
	}

	if targets[1].Mount.Destination != "/logs" {
		t.Errorf("want /logs, got %s", targets[1].Mount.Destination)
	}
}

func TestDiscover_SkipsTmpfs(t *testing.T) {
	t.Parallel()

	mock := &mockRuntime{
		containers: []runtime.ContainerInfo{
			{
				ID:     "c1",
				Name:   "app",
				Labels: nil,
				Mounts: []runtime.MountInfo{
					{
						Type:        runtime.MountTypeVolume,
						Name:        "data",
						Source:      "",
						Destination: "/data",
						ReadOnly:    false,
						Network:     "",
					},
					{
						Type:        runtime.MountTypeTmpfs,
						Name:        "",
						Source:      "",
						Destination: "/tmp",
						ReadOnly:    false,
						Network:     "",
					},
				},
			},
		},
		err: nil,
	}

	targets, err := discovery.Discover(context.Background(), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(targets) != 1 {
		t.Fatalf("want 1 target, got %d", len(targets))
	}

	if targets[0].Mount.Type != runtime.MountTypeVolume {
		t.Errorf("want volume, got %s", targets[0].Mount.Type)
	}
}

func TestDiscover_IncludesBindMounts(t *testing.T) {
	t.Parallel()

	mock := &mockRuntime{
		containers: []runtime.ContainerInfo{
			{
				ID:     "c1",
				Name:   "app",
				Labels: nil,
				Mounts: []runtime.MountInfo{
					{
						Type:        runtime.MountTypeBind,
						Name:        "config",
						Source:      "",
						Destination: "/etc/app",
						ReadOnly:    false,
						Network:     "",
					},
				},
			},
		},
		err: nil,
	}

	targets, err := discovery.Discover(context.Background(), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(targets) != 1 {
		t.Fatalf("want 1 target, got %d", len(targets))
	}

	if targets[0].Mount.Type != runtime.MountTypeBind {
		t.Errorf("want bind, got %s", targets[0].Mount.Type)
	}
}

func TestDiscover_EmptyContainers(t *testing.T) {
	t.Parallel()

	mock := &mockRuntime{
		containers: []runtime.ContainerInfo{},
		err:        nil,
	}

	targets, err := discovery.Discover(context.Background(), mock)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(targets) != 0 {
		t.Fatalf("want 0 targets, got %d", len(targets))
	}
}

func TestDiscover_RuntimeError(t *testing.T) {
	t.Parallel()

	mock := &mockRuntime{
		containers: nil,
		err:        errConnectionRefused,
	}

	_, err := discovery.Discover(context.Background(), mock)
	if err == nil {
		t.Fatal("want error, got nil")
	}

	if !errors.Is(err, errConnectionRefused) {
		t.Errorf("want wrapped original error, got %v", err)
	}
}

func TestGroupByContainer_KeepsDiscoveryOrder(t *testing.T) {
	t.Parallel()

	target := func(id, mount string) discovery.Target {
		return discovery.Target{
			Container: runtime.ContainerInfo{ID: id, Name: "same-name", Labels: nil, Mounts: nil},
			Mount: runtime.MountInfo{
				Type:        runtime.MountTypeVolume,
				Name:        mount,
				Source:      "",
				Destination: "",
				ReadOnly:    false,
				Network:     "",
			},
		}
	}

	groups := discovery.GroupByContainer([]discovery.Target{
		target("b", "1"), target("a", "2"), target("b", "3"),
	})

	got := make([][]string, 0, len(groups))

	for _, group := range groups {
		mounts := make([]string, 0, len(group))
		for _, member := range group {
			mounts = append(mounts, member.Mount.Name)
		}

		got = append(got, mounts)
	}

	want := [][]string{{"1", "3"}, {"2"}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("GroupByContainer() = %v, want %v", got, want)
	}
}

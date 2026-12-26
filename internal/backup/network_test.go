package backup_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lazybytez/conba/internal/backup"
	"github.com/lazybytez/conba/internal/discovery"
)

func TestRun_SkipsNetworkVolumes(t *testing.T) {
	t.Parallel()

	local := makeTarget("app", "/src/local", "local")
	network := makeTarget("app", "/src/shared", "shared")
	network.Mount.Network = "nfs"

	database := makeLabeledTarget("/src/db", "db", map[string]string{
		"conba.pre-backup.command": "dump",
	})
	database.Mount.Network = "nfs"

	backupFn, paths := stubBackupFn()
	streamFn, dumps := recordingStreamFn(nil)

	var buf bytes.Buffer

	err := backup.Run(context.Background(), []discovery.Target{local, network, database},
		optsFor(backupFn, streamFn, true, "host"), textReporter(&buf))
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if len(*paths) != 1 || (*paths)[0] != "/src/local" {
		t.Errorf("backed up %v, want only the local volume", *paths)
	}

	if len(*dumps) != 1 {
		t.Errorf("%d dumps, want the one of the database", len(*dumps))
	}

	if want := "skipping app/shared: on network storage (nfs)"; !strings.Contains(
		buf.String(),
		want,
	) {
		t.Errorf("output misses %q:\n%s", want, buf.String())
	}
}

package restic_test

import (
	"testing"

	"github.com/lazybytez/conba/internal/restic"
)

func TestParseBackupSummary(t *testing.T) {
	t.Parallel()

	output := `{"message_type":"status","percent_done":1}
{"message_type":"summary","data_added":3000000,"data_added_packed":1258291,` +
		`"total_files_processed":340,"total_bytes_processed":1073741824,` +
		`"total_duration":4.04,"snapshot_id":"85cdc525"}
`

	summary, err := restic.ParseBackupSummary([]byte(output))
	if err != nil {
		t.Fatalf("ParseBackupSummary() error = %v", err)
	}

	want := restic.BackupSummary{
		SnapshotID: "85cdc525", Files: 340, BytesProcessed: 1073741824,
		BytesAdded: 1258291, Seconds: 4.04,
	}
	if summary != want {
		t.Errorf("ParseBackupSummary() = %+v, want %+v", summary, want)
	}

	if got := summary.String(); got != "1.20 MiB added, 340 files with 1.00 GiB in 4s" {
		t.Errorf("String() = %q", got)
	}
}

func TestParseBackupSummary_NoJSON(t *testing.T) {
	t.Parallel()

	for _, output := range []string{"", "snapshot saved\n"} {
		_, err := restic.ParseBackupSummary([]byte(output))
		if err == nil {
			t.Errorf("ParseBackupSummary(%q) error = nil", output)
		}
	}
}

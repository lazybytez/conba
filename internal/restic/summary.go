package restic

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/lazybytez/conba/internal/support/format"
)

// BackupSummary describes a finished backup. BytesAdded is what the repository
// grew by, after deduplication and compression.
type BackupSummary struct {
	SnapshotID     string  `json:"snapshot_id"`
	Files          uint64  `json:"total_files_processed"`
	BytesProcessed uint64  `json:"total_bytes_processed"`
	BytesAdded     uint64  `json:"data_added_packed"`
	Seconds        float64 `json:"total_duration"`
}

// ParseBackupSummary reads the summary, the last line of `restic backup --json`.
func ParseBackupSummary(output []byte) (BackupSummary, error) {
	output = bytes.TrimSpace(output)
	line := output[bytes.LastIndexByte(output, '\n')+1:]

	var summary BackupSummary

	err := json.Unmarshal(line, &summary)
	if err != nil {
		return BackupSummary{}, fmt.Errorf("parse backup summary: %w", err)
	}

	return summary, nil
}

// String returns the summary for people, for example
// "1.20 MiB added, 340 files with 1.00 GiB in 4s".
func (s BackupSummary) String() string {
	const precision = 100 * time.Millisecond

	duration := time.Duration(s.Seconds * float64(time.Second)).Round(precision)

	return fmt.Sprintf("%s added, %d files with %s in %s",
		format.Bytes(s.BytesAdded), s.Files, format.Bytes(s.BytesProcessed), duration)
}

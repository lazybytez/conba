package cli

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/lazybytez/conba/internal/report"
	"github.com/lazybytez/conba/internal/restic"
	"github.com/lazybytez/conba/internal/support/format"
)

// hostStatus sums up the snapshots of one host.
type hostStatus struct {
	name      string
	snapshots int
	latest    restic.Snapshot
}

// summarizeHosts returns the status of every host in snapshots, by name. The
// name that conba tagged a snapshot with takes precedence over that of restic.
func summarizeHosts(snapshots []restic.Snapshot) []hostStatus {
	byName := make(map[string]hostStatus)

	for _, snapshot := range snapshots {
		name := extractTag(snapshot.Tags, tagPrefixHostname)
		if name == noTag {
			name = snapshot.Hostname
		}

		host := byName[name]
		host.name = name
		host.snapshots++

		if snapshot.Time.After(host.latest.Time) {
			host.latest = snapshot
		}

		byName[name] = host
	}

	hosts := make([]hostStatus, 0, len(byName))
	for _, host := range byName {
		hosts = append(hosts, host)
	}

	slices.SortFunc(hosts, func(a, b hostStatus) int { return cmp.Compare(a.name, b.name) })

	return hosts
}

func printHosts(out io.Writer, hosts []hostStatus) error {
	if len(hosts) == 0 {
		return nil
	}

	var rows strings.Builder

	rows.WriteString("\nHOST\tSNAPSHOTS\tLATEST\n")

	for _, host := range hosts {
		fmt.Fprintf(&rows, "%s\t%d\t%s\n",
			host.name, host.snapshots, format.Time(host.latest.Time))
	}

	table := tabwriter.NewWriter(out, 0, 0, tablePadding, ' ', 0)

	_, err := io.WriteString(table, rows.String())
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return nil
}

func emitHosts(reporter report.Reporter, hosts []hostStatus) {
	for _, host := range hosts {
		reporter.Emit(report.Event{
			Level: report.LevelInfo,
			Name:  "repo.host",
			Fields: []report.Field{
				report.F("host", host.name),
				report.F("snapshots", host.snapshots),
				report.F("latest", format.Timestamp(host.latest.Time)),
			},
		})
	}
}

package restic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
)

// errPathNotInSnapshot indicates that restic lists nothing for a path.
var errPathNotInSnapshot = errors.New("path is not in the snapshot")

// node is a file or directory in a snapshot, as `restic ls --json` lists it.
type node struct {
	Path string      `json:"path"`
	Type string      `json:"type"`
	UID  int         `json:"uid"`
	GID  int         `json:"gid"`
	Mode fs.FileMode `json:"mode"`
}

func (n node) isDir() bool { return n.Type == "dir" }

// Restore puts the content of the directory sourcePath in the snapshot directly
// into targetPath. When sourcePath is a file, targetPath gets the file. An empty
// sourcePath restores the whole snapshot with its full paths. When dryRun is
// true, restic writes nothing.
func (c *Client) Restore(
	ctx context.Context,
	snapshotID, sourcePath, targetPath string,
	dryRun bool,
) error {
	if sourcePath == "" {
		return c.restore(ctx, snapshotID, targetPath, dryRun)
	}

	source, err := c.findNode(ctx, snapshotID, sourcePath)
	if err != nil {
		return err
	}

	// restic only restores directories this way. That of a file contains
	// nothing else in the snapshot.
	directory := source.Path
	if !source.isDir() {
		directory = path.Dir(source.Path)
	}

	fresh := isMissingOrEmpty(targetPath)

	err = c.restore(ctx, snapshotID+":"+directory, targetPath, dryRun)
	if err != nil {
		return err
	}

	if dryRun || !fresh || !source.isDir() {
		return nil
	}

	return applyAttributes(targetPath, source)
}

func (c *Client) restore(ctx context.Context, source, targetPath string, dryRun bool) error {
	_, err := c.run(ctx, BuildRestoreArgs(source, targetPath, dryRun))
	if err != nil {
		return fmt.Errorf("restic restore: %w", err)
	}

	return nil
}

// findNode returns the node at sourcePath, which restic lists before its content.
func (c *Client) findNode(ctx context.Context, snapshotID, sourcePath string) (node, error) {
	output, err := c.run(ctx, []string{"ls", jsonFlag, snapshotID, sourcePath})
	if err != nil {
		return node{}, fmt.Errorf("restic ls: %w", err)
	}

	lines := bufio.NewReader(bytes.NewReader(output))

	for {
		line, readErr := lines.ReadBytes('\n')

		var found node

		err = json.Unmarshal(line, &found)
		if err == nil && found.Path == path.Clean(sourcePath) {
			return found, nil
		}

		if readErr != nil {
			return node{}, fmt.Errorf("%w: %s", errPathNotInSnapshot, sourcePath)
		}
	}
}

func isMissingOrEmpty(directory string) bool {
	entries, err := os.ReadDir(directory)

	return errors.Is(err, fs.ErrNotExist) || (err == nil && len(entries) == 0)
}

// applyAttributes gives target the owner and mode of source, which restic only
// does for the content. Like in restic, only root can change the owner.
func applyAttributes(target string, source node) error {
	err := os.Lchown(target, source.UID, source.GID)
	if err != nil && os.Geteuid() == 0 {
		return fmt.Errorf("restore owner: %w", err)
	}

	err = os.Chmod(target, source.Mode)
	if err != nil {
		return fmt.Errorf("restore mode: %w", err)
	}

	return nil
}

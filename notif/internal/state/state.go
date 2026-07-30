// Package state is the shared on-disk contract between notif-sink (writer)
// and sb-notif (reader).
//
// Format: a single tab-separated line, written atomically via temp+rename so
// sb-notif -- which polls once per second -- can never observe a partial write.
//
//	<expiry_unix>\t<urgency>\t<appname>\t<summary>
package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Path is the notification state file.
const Path = "/tmp/dwmblocks_notif"

// ColsPath caches the active output width in pixels. Refreshed when a
// display-switch notification fires, so the column budget survives an
// eDP-1 <-> HDMI-1 swap without a restart.
const ColsPath = "/tmp/dwmblocks_cols"

// Entry is one notification pending display in the bar.
type Entry struct {
	Expiry  time.Time
	Urgency string
	AppName string
	Summary string
}

// Write atomically replaces the state file.
func Write(e Entry) error {
	line := fmt.Sprintf("%d\t%s\t%s\t%s\n",
		e.Expiry.Unix(),
		sanitizeField(e.Urgency),
		sanitizeField(e.AppName),
		sanitizeField(e.Summary),
	)

	dir := filepath.Dir(Path)
	tmp, err := os.CreateTemp(dir, ".dwmblocks_notif.*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.WriteString(line); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), Path)
}

// Read returns the current entry. ok is false when there is no entry or it
// has expired; the caller should render nothing in that case.
func Read(now time.Time) (e Entry, ok bool) {
	b, err := os.ReadFile(Path)
	if err != nil {
		return Entry{}, false
	}

	parts := strings.SplitN(strings.TrimRight(string(b), "\n"), "\t", 4)
	if len(parts) < 4 {
		return Entry{}, false
	}

	secs, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return Entry{}, false
	}
	e = Entry{
		Expiry:  time.Unix(secs, 0),
		Urgency: parts[1],
		AppName: parts[2],
		Summary: parts[3],
	}
	if now.After(e.Expiry) {
		return Entry{}, false
	}
	return e, true
}

// Clear removes the state file, collapsing the block.
func Clear() error {
	err := os.Remove(Path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// sanitizeField strips the field separator and newlines so a summary can
// never forge extra fields or extra lines.
func sanitizeField(s string) string {
	return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s)
}

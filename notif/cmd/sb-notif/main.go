// Command sb-notif renders the current notification as a dwmblocks pill.
//
// Prints nothing when there is no live notification, so the block collapses
// and costs zero columns while idle -- matching sb-notifqueue's convention.
//
// Registered in blocks.h at index 0 (leftmost in the right-aligned status),
// so a wide notification shrinks dwm's elastic window-title region rather
// than shoving the other blocks off the bar.
package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/n0ko/dwmblocks/notif/internal/render"
	"github.com/n0ko/dwmblocks/notif/internal/state"
)

// colsMaxAge bounds how stale the cached output width may get. notif-sink
// refreshes it on display-switch; this is the belt-and-braces path for a
// geometry change that arrived without a notification.
const colsMaxAge = 60 * time.Second

// pillPath is the absolute fallback if sb-pill is not on PATH.
const pillPath = "/home/n0ko/.local/bin/statusbar/sb-pill"

func main() {
	now := time.Now()

	entry, ok := state.Read(now)
	if !ok {
		// Expired or absent: drop the stale file so we stop re-reading it,
		// and emit nothing so the block collapses.
		_ = state.Clear()
		return
	}

	body := render.Body(entry.Summary, barPx())
	if strings.TrimSpace(body) == "" {
		return
	}

	// Delegate styling to sb-pill, the single source of truth for pill
	// appearance (per its own header comment).
	color := render.Color(entry.Urgency)
	out, err := exec.Command("sb-pill", color, body).Output()
	if err != nil {
		// dwmblocks' popen() inherits PATH from the session; fall back to
		// the absolute path if sb-pill is not resolvable.
		if out, err = exec.Command(pillPath, color, body).Output(); err != nil {
			return
		}
	}
	os.Stdout.Write(out)
}

// barPx resolves the active output width, preferring the cache written by
// notif-sink and falling back to a live xrandr query at most once per minute.
func barPx() int {
	if fi, err := os.Stat(state.ColsPath); err == nil {
		if time.Since(fi.ModTime()) < colsMaxAge {
			if b, err := os.ReadFile(state.ColsPath); err == nil {
				if px, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && px > 0 {
					return px
				}
			}
		}
	}

	out, err := exec.Command("xrandr", "--query").Output()
	if err != nil {
		return render.DefaultBarPx
	}
	px := render.ParseBarPx(string(out))
	_ = os.WriteFile(state.ColsPath, []byte(strconv.Itoa(px)+"\n"), 0o644)
	return px
}

// Command notif-sink is the dunst `script=` target. dunst invokes it once per
// notification with (appname, summary, body, icon, urgency); it records the
// notification for the status bar and pokes dwmblocks to redraw.
//
// Wired from dunstrc alongside `skip_display = true`, this routes a
// notification to the bar instead of a popup. dunstrc already sets
// `always_run_script = true`, so the script still fires for suppressed rules.
//
// Full text remains available via `dunstctl history`; the bar only ever shows
// a truncated summary.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/n0ko/dwmblocks/notif/internal/render"
	"github.com/n0ko/dwmblocks/notif/internal/state"
)

// dwmblocks signal for the sb-notif block (SIGRTMIN+18).
const signal = "18"

// defaultTTL is how long a notification lingers in the bar.
const defaultTTL = 8 * time.Second

func main() {
	// dunst arg order: appname, summary, body, icon, urgency.
	arg := func(i int) string {
		if len(os.Args) > i {
			return os.Args[i]
		}
		return ""
	}

	appname := arg(1)
	summary := arg(2)
	body := arg(3)
	urgency := arg(5)

	// A summary-less notification still deserves a line; fall back to body.
	if summary == "" {
		summary = body
	}
	if summary == "" {
		summary = appname
	}
	if summary == "" {
		return // nothing renderable
	}

	// A geometry change invalidates the cached column budget. Refresh it
	// here so an eDP-1 <-> HDMI-1 swap re-sizes the field without a restart.
	if appname == "display-switch" {
		refreshCols()
	}

	if err := state.Write(state.Entry{
		Expiry:  time.Now().Add(ttl()),
		Urgency: urgency,
		AppName: appname,
		Summary: summary,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "notif-sink: write state: %v\n", err)
		os.Exit(1)
	}

	// Best-effort redraw. dwmblocks may legitimately not be running.
	_ = exec.Command("pkill", "-RTMIN+"+signal, "dwmblocks").Run()
}

func ttl() time.Duration {
	if v := os.Getenv("DWMBLOCKS_NOTIF_TTL"); v != "" {
		if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return defaultTTL
}

func refreshCols() {
	out, err := exec.Command("xrandr", "--query").Output()
	if err != nil {
		return
	}
	px := render.ParseBarPx(string(out))
	_ = os.WriteFile(state.ColsPath, []byte(strconv.Itoa(px)+"\n"), 0o644)
}

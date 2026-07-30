// Package render turns a notification into a status2d pill body that fits
// the bar without overflowing it.
//
// Two hard constraints from the surrounding C code drive everything here:
//
//  1. dwm's drawstatusbar() treats '^' as the start of a status2d escape
//     (^c#RRGGBB^, ^b#RRGGBB^, ^d^, ^f<n>^, ^r<x,y,w,h>^). A notification
//     summary is untrusted text; a stray '^' would be parsed as markup and
//     could recolour or corrupt the entire bar. It MUST be neutralised.
//
//  2. dwmblocks' getcmd() truncates block output with fgets() at a BYTE
//     boundary, which will happily slice a multi-byte UTF-8 sequence in half
//     and emit a replacement glyph. We therefore truncate by RUNE, well
//     inside the byte cap, so fgets never has cause to cut.
package render

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ColPx is the measured advance width of the bar font,
// "VictorMono Nerd Font Mono:style=Italic:size=9", in pixels.
//
// Measured via XftTextExtentsUtf8 (the same call dwm's drw_font_getexts uses)
// and verified uniform at 7px across ASCII, U+E0B4/U+E0B6 powerline caps and
// nerd-font glyphs -- a true monospace face with no double-width cells.
//
// This is COUPLED to fonts[] in dwm's config.{single,multi,mobile}.h. Change
// the font size there and this must be re-measured, or every budget below is
// computed against the wrong column width. Reference points for this face:
// size 11 -> 8px, size 10 -> 7px, size 9 -> 7px.
const ColPx = 7

// PillOverhead is the column cost of sb-pill's chrome: two powerline caps
// plus the two padding spaces around the body.
const PillOverhead = 4

// Field budget bounds, in columns.
const (
	fieldDivisor = 6  // notification field gets ~1/6 of the bar
	minField     = 24 // below this, truncation makes messages useless
	maxField     = 64 // above this, the window title gets squeezed too hard
	// DefaultBarPx is the conservative fallback: the narrower of the two
	// known outputs (HDMI-1 1920 vs eDP-1 2560). Guessing high would push
	// the status under the tags, where dwm silently hides it.
	DefaultBarPx = 1920
)

// Ellipsis is one column wide in this font.
const Ellipsis = "…"

// MaxBodyBytes bounds the body in BYTES, independently of the column budget.
//
// The column budget alone is not sufficient: dwmblocks' CMDLENGTH is 256
// bytes and getcmd() reads at most CMDLENGTH-delimLen with fgets(), so a
// 60-rune budget of 4-byte nerd-font glyphs (240 bytes) plus sb-pill's
// 71 bytes of chrome would overrun it and be cut mid-sequence -- exactly the
// broken-glyph failure the rune-safe truncation exists to prevent.
//
//	256 (CMDLENGTH) - 71 (pill chrome) - 2 (delim) - 1 (NUL) = 182
const MaxBodyBytes = 180

// Urgency colours, matching the existing bar palette.
const (
	ColorLow      = "#585B70"
	ColorNormal   = "#89DCEB"
	ColorCritical = "#EF3939"
)

// Color maps a dunst urgency to a pill colour.
func Color(urgency string) string {
	switch strings.ToUpper(strings.TrimSpace(urgency)) {
	case "CRITICAL", "2":
		return ColorCritical
	case "LOW", "0":
		return ColorLow
	default:
		return ColorNormal
	}
}

// BodyCols returns how many columns of summary text fit, given the active
// output width in pixels.
func BodyCols(barPx int) int {
	if barPx <= 0 {
		barPx = DefaultBarPx
	}
	field := (barPx / ColPx) / fieldDivisor
	if field < minField {
		field = minField
	}
	if field > maxField {
		field = maxField
	}
	body := field - PillOverhead
	if body < 1 {
		body = 1
	}
	return body
}

// Sanitize makes untrusted notification text safe to embed in the status
// string: status2d markup is neutralised and control characters (which
// dwmblocks reserves for block-click signalling, and drawstatusbar strips)
// are replaced with spaces.
func Sanitize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '^':
			// The one character that must never survive. U+2038 CARET
			// reads identically at a glance but is inert to status2d.
			b.WriteRune('‸')
		case r == utf8.RuneError:
			b.WriteRune(' ')
		case r < ' ' || r == 0x7f:
			b.WriteRune(' ')
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return collapseSpaces(strings.TrimSpace(b.String()))
}

var spaceRun = regexp.MustCompile(` {2,}`)

func collapseSpaces(s string) string { return spaceRun.ReplaceAllString(s, " ") }

// Truncate shortens s to at most max columns, rune-safely, appending an
// ellipsis when it had to cut. Never splits a multi-byte sequence.
func Truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	if max == 1 {
		return Ellipsis
	}
	r := []rune(s)
	return strings.TrimRight(string(r[:max-1]), " ") + Ellipsis
}

// clampBytes trims s to at most MaxBodyBytes, dropping whole runes so a
// multi-byte sequence is never halved.
func clampBytes(s string) string {
	if len(s) <= MaxBodyBytes {
		return s
	}
	r := []rune(s)
	// Reserve room for the ellipsis we are about to append.
	for len(r) > 0 && len(string(r))+len(Ellipsis) > MaxBodyBytes {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + Ellipsis
}

// Body produces the final, bar-safe pill body for a summary: sanitized
// against status2d markup, capped by column budget, then capped again by
// byte budget so dwmblocks' fgets() never has cause to cut.
func Body(summary string, barPx int) string {
	return clampBytes(Truncate(Sanitize(summary), BodyCols(barPx)))
}

// barGeom matches an xrandr "connected" line that carries an active geometry.
var barGeom = regexp.MustCompile(`^(\S+) connected (primary )?(\d+)x(\d+)\+`)

// ParseBarPx extracts the active output width from `xrandr --query` output,
// preferring the primary output. Disconnected or disabled outputs (eDP-1 is
// currently connected but has no mode) carry no geometry and are ignored.
func ParseBarPx(xrandrOut string) int {
	width, primaryWidth := 0, 0
	for _, line := range strings.Split(xrandrOut, "\n") {
		m := barGeom.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		w, err := strconv.Atoi(m[3])
		if err != nil || w <= 0 {
			continue
		}
		if m[2] != "" {
			primaryWidth = w
		}
		if width == 0 || w < width {
			// Fall back to the NARROWEST active output: dwm keeps one
			// global stext drawn only on selmon, so a field sized for
			// the wider panel would overflow on the narrower one.
			width = w
		}
	}
	if primaryWidth > 0 {
		return primaryWidth
	}
	if width > 0 {
		return width
	}
	return DefaultBarPx
}

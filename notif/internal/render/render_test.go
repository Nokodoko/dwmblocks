package render

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeNeutralisesStatus2dMarkup(t *testing.T) {
	// The critical case: dwm's drawstatusbar() would parse '^' as an escape
	// and could recolour the whole bar from untrusted notification text.
	in := "build ^c#FF0000^FAILED^d^"
	got := Sanitize(in)
	if strings.ContainsRune(got, '^') {
		t.Fatalf("Sanitize left a caret in %q", got)
	}
	if !strings.Contains(got, "FAILED") {
		t.Fatalf("Sanitize dropped content: %q", got)
	}
}

func TestSanitizeStripsControlAndCollapsesSpace(t *testing.T) {
	got := Sanitize("a\tb\nc\x01d      e")
	if want := "a b c d e"; got != want {
		t.Fatalf("Sanitize = %q, want %q", got, want)
	}
}

func TestTruncateIsRuneSafe(t *testing.T) {
	// dwmblocks' getcmd() cuts with fgets() at a byte boundary; truncating
	// by rune here is what keeps a multi-byte glyph from being halved.
	in := "󰚩󰒓󰆼󰕕󰖩󰍬" // 6 nerd-font glyphs, 4 bytes each
	got := Truncate(in, 3)

	if !utf8.ValidString(got) {
		t.Fatalf("Truncate produced invalid UTF-8: %q", got)
	}
	if n := utf8.RuneCountInString(got); n != 3 {
		t.Fatalf("Truncate returned %d runes, want 3 (%q)", n, got)
	}
	if !strings.HasSuffix(got, Ellipsis) {
		t.Fatalf("Truncate did not mark elision: %q", got)
	}
}

func TestTruncateLeavesShortStringsAlone(t *testing.T) {
	in := "short"
	if got := Truncate(in, 40); got != in {
		t.Fatalf("Truncate = %q, want %q", got, in)
	}
}

func TestTruncateEdgeCases(t *testing.T) {
	if got := Truncate("abcdef", 0); got != "" {
		t.Fatalf("max=0: got %q, want empty", got)
	}
	if got := Truncate("abcdef", 1); got != Ellipsis {
		t.Fatalf("max=1: got %q, want %q", got, Ellipsis)
	}
}

func TestBodyColsScalesPerOutputAndClamps(t *testing.T) {
	// At ColPx 7 (font size 9):
	// HDMI-1 1920 -> 274 cols -> field 45 -> body 41
	if got, want := BodyCols(1920), 41; got != want {
		t.Fatalf("BodyCols(1920) = %d, want %d", got, want)
	}
	// eDP-1 2560 -> 365 cols -> field 60 -> body 56
	if got, want := BodyCols(2560), 56; got != want {
		t.Fatalf("BodyCols(2560) = %d, want %d", got, want)
	}
	// Absurdly wide must clamp so the window title survives.
	if got := BodyCols(7680); got != maxField-PillOverhead {
		t.Fatalf("BodyCols(7680) = %d, want clamp %d", got, maxField-PillOverhead)
	}
	// Absurdly narrow must clamp up, not collapse to nothing.
	if got := BodyCols(320); got != minField-PillOverhead {
		t.Fatalf("BodyCols(320) = %d, want clamp %d", got, minField-PillOverhead)
	}
	if got := BodyCols(0); got != BodyCols(DefaultBarPx) {
		t.Fatalf("BodyCols(0) should fall back to default")
	}
}

func TestBodyNeverExceedsBudget(t *testing.T) {
	long := strings.Repeat("notification ", 40)
	for _, px := range []int{1920, 2560} {
		got := Body(long, px)
		if n, max := utf8.RuneCountInString(got), BodyCols(px); n > max {
			t.Fatalf("Body(%d) = %d runes, exceeds budget %d", px, n, max)
		}
	}
}

func TestBodyRespectsByteBudgetForWideGlyphs(t *testing.T) {
	// The failure this guards: at 2560px the column budget is 49 runes; 49
	// four-byte nerd-font glyphs is 196 bytes, which plus sb-pill's 71 bytes
	// of chrome overruns dwmblocks' CMDLENGTH of 256 and gets sliced
	// mid-sequence by fgets().
	wide := strings.Repeat("󰚩", 200) // 4 bytes per rune

	for _, px := range []int{1920, 2560, 7680} {
		got := Body(wide, px)
		if len(got) > MaxBodyBytes {
			t.Fatalf("Body(%d) = %d bytes, exceeds MaxBodyBytes %d", px, len(got), MaxBodyBytes)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("Body(%d) produced invalid UTF-8", px)
		}
		// The whole point: chrome + body + delim must fit CMDLENGTH.
		if total := len(got) + 71 + 2; total > 256 {
			t.Fatalf("Body(%d) + pill chrome = %d bytes, exceeds CMDLENGTH 256", px, total)
		}
	}
}

func TestBodyLeavesAsciiUnclamped(t *testing.T) {
	// Byte clamping must not disturb the ordinary ASCII path.
	in := "Backup failed"
	if got := Body(in, 1920); got != in {
		t.Fatalf("Body = %q, want %q", got, in)
	}
}

func TestParseBarPxPrefersPrimary(t *testing.T) {
	// Real shape of this machine: eDP-1 connected but DISABLED (no
	// geometry), HDMI-1 connected and primary at 1920x1080.
	out := `eDP-1 connected (normal left inverted right x axis y axis)
   2560x1600    180.00 +  60.00 +
HDMI-1 connected primary 1920x1080+0+0 (normal left inverted right x axis y axis) 509mm x 286mm
   1920x1080     60.00*+
DP-1 disconnected (normal left inverted right x axis y axis)`

	if got, want := ParseBarPx(out), 1920; got != want {
		t.Fatalf("ParseBarPx = %d, want %d", got, want)
	}
}

func TestParseBarPxFallsBackToNarrowestActive(t *testing.T) {
	// No primary flagged: must pick the NARROWEST active output, because
	// dwm keeps one global stext drawn only on selmon -- a field sized for
	// the wider panel would overflow and vanish under the tags.
	out := `eDP-1 connected 2560x1600+0+0 (normal)
HDMI-1 connected 1920x1080+2560+0 (normal)`

	if got, want := ParseBarPx(out), 1920; got != want {
		t.Fatalf("ParseBarPx = %d, want %d", got, want)
	}
}

func TestParseBarPxIgnoresDisabledAndGarbage(t *testing.T) {
	if got, want := ParseBarPx("eDP-1 connected (normal)\nDP-1 disconnected"), DefaultBarPx; got != want {
		t.Fatalf("ParseBarPx = %d, want default %d", got, want)
	}
	if got, want := ParseBarPx(""), DefaultBarPx; got != want {
		t.Fatalf("ParseBarPx(empty) = %d, want %d", got, want)
	}
}

func TestColorByUrgency(t *testing.T) {
	for in, want := range map[string]string{
		"CRITICAL": ColorCritical,
		"critical": ColorCritical,
		"2":        ColorCritical,
		"LOW":      ColorLow,
		"0":        ColorLow,
		"NORMAL":   ColorNormal,
		"":         ColorNormal,
		"weird":    ColorNormal,
	} {
		if got := Color(in); got != want {
			t.Fatalf("Color(%q) = %s, want %s", in, got, want)
		}
	}
}

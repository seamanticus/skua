package ui

import (
	"context"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/seamanticus/skua/config"
	"github.com/seamanticus/skua/lib/log"
	"go.rockorager.dev/vaxis"
)

// translucency makes the theme's background translucent on terminals that
// apply their own background alpha: skua sets the terminal's default
// background to the theme's, with the alpha of theme-background-alpha, and
// draws that colour as the default one, which the terminal blends.
//
// Only the main goroutine uses it, from Initialize, Render, Suspend and Close.
type translucency struct {
	tty   *os.File
	alpha float64
	// sent is the background last given to the terminal, 0 when none.
	sent vaxis.Color
}

// osc111 restores the terminal's configured background, alpha included.
const osc111 = "\x1b]111\x1b\\"

// backgroundSequence is the OSC 11 sequence setting the terminal's default
// background to c at alpha, in the urxvt form "[percent]#rrggbb" that foot
// and urxvt read; ok is false when c is not an RGB colour.
func backgroundSequence(c vaxis.Color, alpha float64) (seq string, ok bool) {
	p := c.Params()
	if len(p) != 3 {
		return "", false
	}
	percent := int(math.Round(float64(min(max(alpha, 0), 1) * 100)))
	return fmt.Sprintf("\x1b]11;[%d]#%02x%02x%02x\x1b\\", percent, p[0], p[1], p[2]), true
}

// startTranslucency tries theme-background-alpha on the terminal: below 1 it
// sets the background and asks it back. Any terminal may accept; one that
// answers with another colour, or not at all, keeps the solid fill.
func startTranslucency(vx *vaxis.Vaxis) *translucency {
	alpha := config.Ui().ThemeBackgroundAlpha
	if alpha >= 1 {
		return nil
	}
	bg := themeBackground()
	seq, ok := backgroundSequence(bg, alpha)
	if !ok {
		log.Debugf("theme-background-alpha: the theme has no RGB background")
		return nil
	}
	if !vx.CanReportBackgroundColor() {
		log.Debugf("theme-background-alpha: the terminal cannot report its background")
		return nil
	}
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		log.Warnf("theme-background-alpha: %v", err)
		return nil
	}
	t := &translucency{tty: tty, alpha: alpha}
	t.write(seq)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	got := vx.QueryBackgroundContext(ctx)
	if !sameRGB(got, bg) {
		log.Debugf("theme-background-alpha: terminal answered %v, not %v: solid fill", got.Params(), bg.Params())
		t.write(osc111)
		_ = tty.Close()
		return nil
	}
	t.sent = bg
	log.Debugf("theme-background-alpha: %.2f applied by the terminal", alpha)
	return t
}

func themeBackground() vaxis.Color {
	return config.Ui().GetStyle(config.STYLE_DEFAULT).Background
}

func sameRGB(a, b vaxis.Color) bool {
	pa, pb := a.Params(), b.Params()
	return len(pa) == 3 && len(pb) == 3 && pa[0] == pb[0] && pa[1] == pb[1] && pa[2] == pb[2]
}

func (t *translucency) write(seq string) {
	if _, err := t.tty.WriteString(seq); err != nil {
		log.Warnf("theme-background-alpha: %v", err)
	}
}

// background is the colour drawn as the terminal default, 0 when off. It
// follows :theme: a new background is sent to the terminal first.
func (t *translucency) background() vaxis.Color {
	if t == nil {
		return 0
	}
	bg := themeBackground()
	if bg != t.sent {
		seq, ok := backgroundSequence(bg, t.alpha)
		if !ok {
			// A theme without an RGB background: back to solid colours.
			t.write(osc111)
			t.sent = 0
			return 0
		}
		t.write(seq)
		t.sent = bg
	}
	return bg
}

// pause gives the terminal its own background back, for a suspend or exit.
func (t *translucency) pause() {
	if t != nil && t.sent != 0 {
		t.write(osc111)
	}
}

// resume sets the theme's background again after pause.
func (t *translucency) resume() {
	if t == nil || t.sent == 0 {
		return
	}
	if seq, ok := backgroundSequence(t.sent, t.alpha); ok {
		t.write(seq)
	}
}

func (t *translucency) close() {
	if t == nil {
		return
	}
	t.pause()
	_ = t.tty.Close()
}

// seeThrough draws the translucent background as the terminal default.
func seeThrough(s vaxis.Style) vaxis.Style {
	if bg := state.seeThrough; bg != 0 && s.Background == bg {
		s.Background = vaxis.ColorDefault
	}
	return s
}

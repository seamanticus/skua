package ui

import (
	"testing"

	"go.rockorager.dev/vaxis"
)

// evidence: witnesses
func TestBackgroundSequence(t *testing.T) {
	tests := []struct {
		c     vaxis.Color
		alpha float64
		want  string
		ok    bool
	}{
		{vaxis.HexColor(0x1a1b26), 0.85, "\x1b]11;[85]#1a1b26\x1b\\", true},
		{vaxis.HexColor(0x000000), 0, "\x1b]11;[0]#000000\x1b\\", true},
		{vaxis.HexColor(0xffffff), 1, "\x1b]11;[100]#ffffff\x1b\\", true},
		{vaxis.HexColor(0x0a0b0c), 0.005, "\x1b]11;[1]#0a0b0c\x1b\\", true},
		{vaxis.HexColor(0x0a0b0c), 1.5, "\x1b]11;[100]#0a0b0c\x1b\\", true},
		{vaxis.IndexColor(4), 0.5, "", false},
		{vaxis.ColorDefault, 0.5, "", false},
	}
	for _, tt := range tests {
		got, ok := backgroundSequence(tt.c, tt.alpha)
		if got != tt.want || ok != tt.ok {
			t.Errorf("backgroundSequence(%v, %v) = %q, %v; want %q, %v", tt.c.Params(), tt.alpha, got, ok, tt.want, tt.ok)
		}
	}
}

// evidence: witnesses
func TestSameRGB(t *testing.T) {
	tests := []struct {
		a, b vaxis.Color
		want bool
	}{
		{vaxis.HexColor(0x1a1b26), vaxis.RGBColor(0x1a, 0x1b, 0x26), true},
		{vaxis.HexColor(0x1a1b26), vaxis.HexColor(0x1a1b27), false},
		// a terminal that does not answer gives the default colour
		{vaxis.ColorDefault, vaxis.HexColor(0x000000), false},
		{vaxis.IndexColor(0), vaxis.HexColor(0x000000), false},
	}
	for _, tt := range tests {
		if got := sameRGB(tt.a, tt.b); got != tt.want {
			t.Errorf("sameRGB(%v, %v) = %v", tt.a.Params(), tt.b.Params(), got)
		}
	}
}

func TestSeeThrough(t *testing.T) {
	bg := vaxis.HexColor(0x1a1b26)
	surface := vaxis.HexColor(0x222430)
	saved := state.seeThrough
	t.Cleanup(func() { state.seeThrough = saved })

	state.seeThrough = 0
	if got := seeThrough(vaxis.Style{Background: bg}); got.Background != bg {
		t.Error("off: the background changed")
	}
	state.seeThrough = bg
	if got := seeThrough(vaxis.Style{Background: bg, Foreground: surface}); got.Background != vaxis.ColorDefault || got.Foreground != surface {
		t.Errorf("on: got %+v, want the default background and the foreground kept", got)
	}
	if got := seeThrough(vaxis.Style{Background: surface}); got.Background != surface {
		t.Error("on: a surface lost its own colour")
	}
}

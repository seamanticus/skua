package ui

import (
	"testing"

	"go.rockorager.dev/vaxis"
)

// evidence: witnesses
func TestIgnoredKey(t *testing.T) {
	tests := []struct {
		name string
		key  vaxis.Key
		want bool
	}{
		{"press", vaxis.Key{Keycode: 'z'}, false},
		{"shifted press", vaxis.Key{Keycode: 'm', ShiftedCode: 'M', Modifiers: vaxis.ModShift}, false},
		{"repeat", vaxis.Key{Keycode: 'j', EventType: vaxis.EventRepeat}, false},
		{"release", vaxis.Key{Keycode: 'z', EventType: vaxis.EventRelease}, true},
		{"left shift alone", vaxis.Key{Keycode: vaxis.KeyLeftShift, Modifiers: vaxis.ModShift}, true},
		{"right control alone", vaxis.Key{Keycode: vaxis.KeyRightControl}, true},
		{"level 5 shift alone", vaxis.Key{Keycode: vaxis.KeyL5Shift}, true},
		{"keypad 0 (after the range)", vaxis.Key{Keycode: vaxis.KeyKeyPad0}, false},
		{"media mute (before the range)", vaxis.Key{Keycode: vaxis.KeyMediaMute}, false},
	}
	for _, tt := range tests {
		if got := ignoredKey(tt.key); got != tt.want {
			t.Errorf("%s: ignoredKey = %v, want %v", tt.name, got, tt.want)
		}
	}
}

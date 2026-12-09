package app

import "github.com/seamanticus/skua/config"

// themeBarWidth is the width of the :theme bar, in columns.
const themeBarWidth = 34

// NewThemeBar returns a list of lines, pinned to the right edge of the
// screen at full height so the interface stays visible beside it. onMove
// previews the highlighted line; done receives the chosen line, or "" on
// escape.
func NewThemeBar(lines []string, current string, onMove, done func(string)) Dialog {
	// The global UI config, not an account's: a preview reloads its theme,
	// so the bar recolours along with the rest.
	list := NewListBox("Theme: <Enter> keep, <Esc> cancel", lines,
		config.Ui(), done).OnMove(onMove).Select(current)
	return NewDialog(list,
		func(w int) int { return max(w-themeBarWidth, 0) },
		func(int) int { return 0 },
		func(w int) int { return min(themeBarWidth, w) },
		func(h int) int { return h },
	)
}

package commands

import (
	"fmt"
	"strings"

	"github.com/seamanticus/skua/app"
	"github.com/seamanticus/skua/config"
)

type Theme struct {
	Name string `opt:"name" required:"false" complete:"CompleteName" desc:"Theme to switch to."`
}

func init() {
	Register(Theme{})
}

func (Theme) Description() string {
	return "Pick a theme, previewing each, and save it to skua.conf."
}

func (Theme) Context() CommandContext {
	return GLOBAL
}

func (Theme) Aliases() []string {
	return []string{"theme"}
}

func (*Theme) CompleteName(arg string) []string {
	return FilterList(themeIDs(), arg, nil)
}

// themeIDs lists the theme names usable in the theme option.
func themeIDs() []string {
	themes := config.Themes(config.Ui().ThemeDirs)
	ids := make([]string, len(themes))
	for i, t := range themes {
		ids[i] = t.ID
	}
	return ids
}

func (t Theme) Execute([]string) error {
	if t.Name != "" {
		return applyTheme(t.Name)
	}
	original := config.Ui().ThemeName
	themes := config.Themes(config.Ui().ThemeDirs)
	lines := make([]string, len(themes))
	ids := make(map[string]string, len(themes))
	current := ""
	for i, th := range themes {
		lines[i] = themeLine(th)
		ids[lines[i]] = th.ID
		if th.ID == original {
			current = lines[i]
		}
	}
	preview := func(line string) {
		id, ok := ids[line]
		if !ok {
			return
		}
		if err := loadTheme(id); err != nil {
			app.PushError(err.Error())
		}
	}
	done := func(line string) {
		app.CloseDialog()
		if id, ok := ids[line]; ok {
			if err := applyTheme(id); err != nil {
				app.PushError(err.Error())
			}
			return
		}
		if err := loadTheme(original); err != nil {
			app.PushError(err.Error())
		}
	}
	app.AddDialog(app.NewThemeBar(lines, current, preview, done))
	return nil
}

// themeLine is how a theme is listed in the bar: its name, and whether it
// is dark or light when the file says so.
func themeLine(t config.ThemeInfo) string {
	var b strings.Builder
	b.WriteString(t.Name)
	if t.Name != t.ID {
		fmt.Fprintf(&b, " (%s)", t.ID)
	}
	if t.Shade != "" {
		fmt.Fprintf(&b, " - %s", t.Shade)
	}
	return b.String()
}

// applyTheme switches to the theme, redraws every view with it and writes
// it to skua.conf.
func applyTheme(id string) error {
	if err := loadTheme(id); err != nil {
		return err
	}
	reconfigureViews()
	path, err := config.SaveTheme(id)
	if err != nil {
		return fmt.Errorf("theme %s applied, but not saved: %w", id, err)
	}
	app.PushSuccess(fmt.Sprintf("Theme %s saved to %s", id, path))
	return nil
}

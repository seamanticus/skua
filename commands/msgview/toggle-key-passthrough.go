package msgview

import (
	"github.com/seamanticus/skua/app"
	"github.com/seamanticus/skua/commands"
	"github.com/seamanticus/skua/config"
)

type ToggleKeyPassthrough struct{}

func init() {
	commands.Register(ToggleKeyPassthrough{})
}

func (ToggleKeyPassthrough) Description() string {
	return "Enter or exit the passthrough key bindings context."
}

func (ToggleKeyPassthrough) Context() commands.CommandContext {
	return commands.MESSAGE_VIEWER
}

func (ToggleKeyPassthrough) Aliases() []string {
	return []string{"toggle-key-passthrough"}
}

func (ToggleKeyPassthrough) Execute(args []string) error {
	app.SetKeyPassthrough(!config.Viewer().KeyPassthrough)
	return nil
}

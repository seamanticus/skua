package commands

import (
	"github.com/seamanticus/skua/app"
)

type Repeat struct{}

func init() {
	Register(Repeat{})
}

func (Repeat) Description() string {
	return "Repeat skua's last executed command."
}

func (Repeat) Context() CommandContext {
	return GLOBAL
}

func (Repeat) Aliases() []string {
	return []string{"repeat"}
}

func (Repeat) Execute(args []string) error {
	return app.ExecuteLastCommand()
}

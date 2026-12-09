package commands

import (
	"errors"
	"os"

	"github.com/seamanticus/skua/app"
	"github.com/seamanticus/skua/lib/xdg"
)

var previousDir string

type ChangeDirectory struct {
	Target string `opt:"directory" default:"~" complete:"CompleteTarget" desc:"Target directory."`
}

func init() {
	Register(ChangeDirectory{})
}

func (ChangeDirectory) Description() string {
	return "Change skua's current working directory."
}

func (ChangeDirectory) Context() CommandContext {
	return GLOBAL
}

func (ChangeDirectory) Aliases() []string {
	return []string{"cd"}
}

func (*ChangeDirectory) CompleteTarget(arg string) []string {
	return CompletePath(arg, true)
}

func (cd ChangeDirectory) Execute(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if cd.Target == "-" {
		if previousDir == "" {
			return errors.New("no previous folder to return to")
		} else {
			cd.Target = previousDir
		}
	}
	target := xdg.ExpandHome(cd.Target)
	if err := os.Chdir(target); err == nil {
		previousDir = cwd
		app.UpdateStatus()
	}
	return err
}

package commands

import (
	"fmt"
	"time"

	"github.com/seamanticus/skua/app"
	"github.com/seamanticus/skua/lib/log"
)

type Version struct{}

func init() {
	Register(Version{})
}

func (Version) Description() string {
	return "Display the version of the running skua instance."
}

func (Version) Context() CommandContext {
	return GLOBAL
}

func (Version) Aliases() []string {
	return []string{"version"}
}

func (p Version) Execute(args []string) error {
	app.PushStatus(fmt.Sprint("skua "+log.BuildInfo), 20*time.Second)
	return nil
}

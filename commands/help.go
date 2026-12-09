package commands

import (
	"fmt"

	"github.com/seamanticus/skua/app"
	"github.com/seamanticus/skua/config"
	"github.com/seamanticus/skua/lib/docs"
)

type Help struct {
	Topic string `opt:"topic" action:"ParseTopic" default:"skua" complete:"CompleteTopic" desc:"Help topic."`
}

func init() {
	Register(Help{})
}

func (Help) Description() string {
	return "Display a documentation page in the embedded terminal."
}

func (Help) Context() CommandContext {
	return GLOBAL
}

func (Help) Aliases() []string {
	return []string{"help", "man"}
}

func (*Help) CompleteTopic(arg string) []string {
	var topics []string
	for _, p := range docs.Pages(config.SearchDirs) {
		topic := p.Topic
		if p.Description != "" {
			topic += "\n" + p.Description
		}
		topics = append(topics, topic)
	}
	topics = append(topics, "keys\nDisplay contextual key bindings.")
	return FilterList(topics, arg, nil)
}

func (h *Help) ParseTopic(arg string) error {
	if _, ok := docs.Pages(config.SearchDirs)[arg]; ok || arg == "keys" {
		h.Topic = arg
		return nil
	}
	return fmt.Errorf("unknown topic %q", arg)
}

func (h Help) Execute(args []string) error {
	if h.Topic == "keys" {
		app.AddDialog(app.DefaultDialog(
			app.NewListBox(
				"Bindings: Press <Esc> or <Enter> to close. "+
					"Start typing to filter bindings.",
				app.HumanReadableBindings(),
				app.SelectedAccountUiConfig(),
				func(_ string) {
					app.CloseDialog()
				},
			),
		))
		return nil
	}
	cmd, err := HelpCommand(h.Topic)
	if err != nil {
		return err
	}
	term := Term{Cmd: cmd}
	return term.Execute(args)
}

// HelpCommand is the command showing the documentation of topic.
func HelpCommand(topic string) ([]string, error) {
	return docs.Command(config.SearchDirs, topic, config.General().TempDir, config.Viewer().Pager)
}

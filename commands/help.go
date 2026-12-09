package commands

import (
	"fmt"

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
	topics = append(topics, keysTopic+"\nSame as "+docs.ShortcutsTopic+".")
	return FilterList(topics, arg, nil)
}

func (h *Help) ParseTopic(arg string) error {
	if _, ok := docs.Pages(config.SearchDirs)[arg]; ok || arg == keysTopic {
		h.Topic = arg
		return nil
	}
	return fmt.Errorf("unknown topic %q", arg)
}

// keysTopic is the short name of the shortcuts page, bound to ? by default.
const keysTopic = "keys"

func (h Help) Execute(args []string) error {
	if h.Topic == keysTopic {
		h.Topic = docs.ShortcutsTopic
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

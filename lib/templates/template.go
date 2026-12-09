package templates

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"reflect"
	"text/template"

	"github.com/seamanticus/skua"
	"github.com/seamanticus/skua/lib/xdg"
	"github.com/seamanticus/skua/models"
)

// findTemplate reads templateName from the first of templateDirs that has
// it, then from the built-in templates.
func findTemplate(templateName string, templateDirs []string) ([]byte, error) {
	for _, dir := range templateDirs {
		if b, err := os.ReadFile(xdg.ExpandHome(dir, templateName)); err == nil {
			return b, nil
		}
	}
	if b, err := fs.ReadFile(skua.Templates(), templateName); err == nil {
		return b, nil
	}
	return nil, fmt.Errorf(
		"can't find template %q in any of %v or the built-in templates", templateName, templateDirs)
}

func ParseTemplateFromFile(
	name string, dirs []string, data models.TemplateData,
) (io.Reader, error) {
	text, err := findTemplate(name, dirs)
	if err != nil {
		return nil, err
	}
	emailTemplate, err := template.New(name).Funcs(templateFuncs).Parse(string(text))
	if err != nil {
		return nil, err
	}

	var body bytes.Buffer
	if err := Render(emailTemplate, &body, data); err != nil {
		return nil, err
	}
	return &body, nil
}

func ParseTemplate(name, content string) (*template.Template, error) {
	return template.New(name).Funcs(templateFuncs).Parse(content)
}

func Render(t *template.Template, w io.Writer, data models.TemplateData) error {
	return t.Execute(w, data)
}

// builtins is a slice of keywords and functions built into the Go standard
// library for templates. Since they are not exported, they are hardcoded here.
var builtins = []string{
	// from the Go standard library: src/text/template/parse/lex.go
	"block",
	"break",
	"continue",
	"define",
	"else",
	"end",
	"if",
	"range",
	"nil",
	"template",
	"with",

	// from the Go standard library: src/text/template/funcs.go
	"and",
	"call",
	"html",
	"index",
	"slice",
	"js",
	"len",
	"not",
	"or",
	"print",
	"printf",
	"println",
	"urlquery",
	"eq",
	"ge",
	"gt",
	"le",
	"lt",
	"ne",
}

func Terms() []string {
	var s []string
	t := reflect.TypeFor[models.TemplateData]()
	for method := range t.Methods() {
		s = append(s, "."+method.Name)
	}
	for fnStr := range templateFuncs {
		s = append(s, fnStr)
	}
	s = append(s, builtins...)
	return s
}

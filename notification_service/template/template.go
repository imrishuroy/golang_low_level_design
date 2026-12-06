package template

// Manager is the interface NotificationService depends on for template operations.
//
// Note: this package is named "template", which shadows Go's standard library
// packages text/template and html/template within this module. If you ever need
// those packages here, alias them on import (e.g. import stdtmpl "text/template").
type Manager interface {
	AddTemplate(id string, tmpl string)
	GetTemplate(id string) (string, bool)
	RenderTemplate(id string, vars map[string]string) (string, error)
}

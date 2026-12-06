package template

import (
	"fmt"
	"strings"
	"sync"
)

// TemplateManager is the in-memory implementation of Manager.
// Read-heavy: templates are loaded once at startup and rendered on every notification.
// RWMutex lets unlimited goroutines render concurrently; writes are exclusive.
type TemplateManager struct {
	templates map[string]string
	mu        sync.RWMutex
}

func NewTemplateManager() *TemplateManager {
	return &TemplateManager{
		templates: make(map[string]string),
	}
}

func (t *TemplateManager) AddTemplate(id string, tmpl string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.templates[id] = tmpl
}

func (t *TemplateManager) GetTemplate(id string) (string, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	tmpl, ok := t.templates[id]
	return tmpl, ok
}

// RenderTemplate fetches the template and replaces every {key} with vars[key].
// Returns an error if the template ID is not found.
// Placeholders with no matching variable in vars are left unchanged.
func (t *TemplateManager) RenderTemplate(id string, vars map[string]string) (string, error) {
	t.mu.RLock()
	tmpl, ok := t.templates[id]
	t.mu.RUnlock()

	if !ok {
		return "", fmt.Errorf("template %q not found", id)
	}

	// strings.NewReplacer does a single pass over the string regardless of
	// variable count, which is more efficient than calling ReplaceAll once per variable.
	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, "{"+k+"}", v)
	}

	return strings.NewReplacer(pairs...).Replace(tmpl), nil
}

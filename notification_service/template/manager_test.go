package template

// Tests run with: go test ./template/... -race -v

import (
	"strings"
	"sync"
	"testing"
)

// ---- AddTemplate / GetTemplate ----

func TestGetTemplate_ReturnsAddedTemplate(t *testing.T) {
	tm := NewTemplateManager()
	tm.AddTemplate("greet", "Hello {name}!")
	tmpl, ok := tm.GetTemplate("greet")
	if !ok {
		t.Fatal("expected template to exist after AddTemplate")
	}
	if tmpl != "Hello {name}!" {
		t.Errorf("unexpected template body: %q", tmpl)
	}
}

func TestGetTemplate_UnknownID_ReturnsFalse(t *testing.T) {
	tm := NewTemplateManager()
	_, ok := tm.GetTemplate("does-not-exist")
	if ok {
		t.Error("expected ok=false for unknown template ID")
	}
}

func TestAddTemplate_OverwritesExisting(t *testing.T) {
	tm := NewTemplateManager()
	tm.AddTemplate("msg", "v1")
	tm.AddTemplate("msg", "v2")
	tmpl, _ := tm.GetTemplate("msg")
	if tmpl != "v2" {
		t.Errorf("expected overwrite to v2, got %q", tmpl)
	}
}

// ---- RenderTemplate ----

func TestRenderTemplate_ReplacesAllVariables(t *testing.T) {
	tm := NewTemplateManager()
	tm.AddTemplate("order", "Hi {name}, order {id} shipped!")
	got, err := tm.RenderTemplate("order", map[string]string{
		"name": "Alice",
		"id":   "ORD-42",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Hi Alice, order ORD-42 shipped!"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderTemplate_UnknownPlaceholder_LeftAsIs(t *testing.T) {
	tm := NewTemplateManager()
	tm.AddTemplate("msg", "Hello {name}, your code is {code}!")
	// Only provide "name", not "code".
	got, err := tm.RenderTemplate("msg", map[string]string{"name": "Bob"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(got, "{code}") {
		t.Errorf("expected unknown placeholder to remain: got %q", got)
	}
	if !strings.Contains(got, "Bob") {
		t.Errorf("expected known placeholder to be replaced: got %q", got)
	}
}

func TestRenderTemplate_NilVars_DoesNotPanic(t *testing.T) {
	tm := NewTemplateManager()
	tm.AddTemplate("plain", "No placeholders here.")
	got, err := tm.RenderTemplate("plain", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "No placeholders here." {
		t.Errorf("unexpected result: %q", got)
	}
}

func TestRenderTemplate_UnknownID_ReturnsError(t *testing.T) {
	tm := NewTemplateManager()
	_, err := tm.RenderTemplate("missing", map[string]string{"x": "y"})
	if err == nil {
		t.Error("expected error for unknown template ID")
	}
}

func TestRenderTemplate_EmptyTemplate_ReturnsEmptyString(t *testing.T) {
	tm := NewTemplateManager()
	tm.AddTemplate("empty", "")
	got, err := tm.RenderTemplate("empty", map[string]string{"x": "y"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "" {
		t.Errorf("expected empty string, got %q", got)
	}
}

// ---- Concurrency ----

// TestConcurrentReadsAndWrites confirms that concurrent renders and additions
// do not cause data races.
// Run with: go test -race ./template/...
func TestConcurrentReadsAndWrites(t *testing.T) {
	tm := NewTemplateManager()
	tm.AddTemplate("base", "Hello {name}!")

	var wg sync.WaitGroup
	// 50 concurrent renders
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = tm.RenderTemplate("base", map[string]string{"name": "World"})
		}()
	}
	// 10 concurrent writes
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tm.AddTemplate("base", "Updated template")
		}()
	}
	wg.Wait()
}

package main

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed static
var staticFS embed.FS

type Question struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type FileEntry struct {
	Name    string `json:"name"`    // display name (relative to question dir)
	RelPath string `json:"relPath"` // relative to repo root
	Type    string `json:"type"`    // whiteboard | lld | design | readme | other | code | test
}

type QuestionDetail struct {
	ID   string      `json:"id"`
	Name string      `json:"name"`
	Docs []FileEntry `json:"docs"`
	Code []FileEntry `json:"code"`
}

var repoRoot string

var skipDirs = map[string]bool{
	"lld-site":    true,
	"inheritance": true,
	"interface":   true,
}

func main() {
	repoRoot = findRepoRoot()
	log.Printf("Repo root: %s", repoRoot)

	staticContent, err := fs.Sub(staticFS, "static")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/questions", handleQuestions)
	mux.HandleFunc("/api/references", handleReferences)
	mux.HandleFunc("/api/question/", handleQuestion)
	mux.HandleFunc("/api/file", handleFile)
	mux.Handle("/", http.FileServer(http.FS(staticContent)))

	log.Println("LLD Study → http://localhost:3002")
	log.Fatal(http.ListenAndServe(":3002", mux))
}

func findRepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "."
}

func handleQuestions(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, discoverQuestions())
}

func handleReferences(w http.ResponseWriter, r *http.Request) {
	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		jsonResponse(w, []FileEntry{})
		return
	}
	var refs []FileEntry
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".md") && !strings.HasPrefix(name, ".") {
			refs = append(refs, FileEntry{Name: name, RelPath: name, Type: "reference"})
		}
	}
	jsonResponse(w, refs)
}

func handleQuestion(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/question/")
	if id == "" {
		http.Error(w, "missing question id", http.StatusBadRequest)
		return
	}
	detail := getQuestionDetail(id)
	if detail == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	jsonResponse(w, detail)
}

func handleFile(w http.ResponseWriter, r *http.Request) {
	relPath := r.URL.Query().Get("path")
	if relPath == "" {
		http.Error(w, "missing path", http.StatusBadRequest)
		return
	}
	fullPath := filepath.Join(repoRoot, relPath)
	rel, err := filepath.Rel(repoRoot, fullPath)
	if err != nil || strings.HasPrefix(rel, "..") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	content, err := os.ReadFile(fullPath)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(content)
}

func discoverQuestions() []Question {
	entries, err := os.ReadDir(repoRoot)
	if err != nil {
		return nil
	}
	var questions []Question
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if skipDirs[name] || strings.HasPrefix(name, ".") {
			continue
		}
		if hasLLDContent(filepath.Join(repoRoot, name)) {
			questions = append(questions, Question{ID: name, Name: formatName(name)})
		}
	}
	sort.Slice(questions, func(i, j int) bool {
		return questions[i].Name < questions[j].Name
	})
	return questions
}

func hasLLDContent(dir string) bool {
	hasMd, hasGo := false, false
	fs.WalkDir(os.DirFS(dir), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".md") {
			hasMd = true
		}
		if strings.HasSuffix(d.Name(), ".go") {
			hasGo = true
		}
		return nil
	})
	return hasMd && hasGo
}

func formatName(id string) string {
	s := id
	s = strings.TrimPrefix(s, "go_")
	s = strings.TrimSuffix(s, "_lld")
	parts := strings.Split(s, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func getQuestionDetail(id string) *QuestionDetail {
	dirPath := filepath.Join(repoRoot, id)
	if _, err := os.Stat(dirPath); err != nil {
		return nil
	}

	var docs, code []FileEntry

	filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			return nil
		}
		// Skip binary/compiled files (no extension or known binary names)
		if !strings.Contains(name, ".") {
			return nil
		}

		relPath, _ := filepath.Rel(repoRoot, path)
		relPath = filepath.ToSlash(relPath)
		displayName, _ := filepath.Rel(dirPath, path)
		displayName = filepath.ToSlash(displayName)

		if strings.HasSuffix(name, ".md") {
			docs = append(docs, FileEntry{
				Name:    displayName,
				RelPath: relPath,
				Type:    categorizeMd(name),
			})
		} else if strings.HasSuffix(name, ".go") {
			fType := "code"
			if strings.HasSuffix(name, "_test.go") {
				fType = "test"
			}
			code = append(code, FileEntry{
				Name:    displayName,
				RelPath: relPath,
				Type:    fType,
			})
		}
		return nil
	})

	typeOrder := map[string]int{"whiteboard": 0, "lld": 1, "design": 2, "readme": 3, "other": 4}
	sort.Slice(docs, func(i, j int) bool {
		oi, oj := typeOrder[docs[i].Type], typeOrder[docs[j].Type]
		if oi != oj {
			return oi < oj
		}
		return docs[i].Name < docs[j].Name
	})

	sort.Slice(code, func(i, j int) bool {
		if code[i].Name == "main.go" {
			return true
		}
		if code[j].Name == "main.go" {
			return false
		}
		hasSubI := strings.Contains(code[i].Name, "/")
		hasSubJ := strings.Contains(code[j].Name, "/")
		if hasSubI != hasSubJ {
			return !hasSubI
		}
		if code[i].Type != code[j].Type {
			return code[i].Type == "code"
		}
		return code[i].Name < code[j].Name
	})

	return &QuestionDetail{
		ID:   id,
		Name: formatName(id),
		Docs: docs,
		Code: code,
	}
}

func categorizeMd(name string) string {
	upper := strings.ToUpper(name)
	switch {
	case strings.Contains(upper, "WHITEBOARD"):
		return "whiteboard"
	case strings.Contains(upper, "LLD") || strings.Contains(upper, "GUIDE"):
		return "lld"
	case strings.Contains(upper, "DESIGN"):
		return "design"
	case strings.Contains(upper, "README"):
		return "readme"
	default:
		return "other"
	}
}

func jsonResponse(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

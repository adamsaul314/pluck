package harness_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/txtar"

	"github.com/adamsaul314/pluck/internal/files"
	"github.com/adamsaul314/pluck/internal/harness"
	"github.com/adamsaul314/pluck/internal/plugin"
)

// TestRender renders each fixture in testdata/*.txtar and compares the
// result with the fixture's expected files.
//
// A fixture's comment names the harness ("harness: claude"). Files under in/
// are the package as it sits in plugins/pkg/ in the marketplace; files under
// want/ are exactly the files the harness should render, at repo paths.
func TestRender(t *testing.T) {
	paths, err := filepath.Glob("testdata/*.txtar")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".txtar"), func(t *testing.T) {
			ar, err := txtar.ParseFile(path)
			if err != nil {
				t.Fatal(err)
			}
			name, ok := strings.CutPrefix(strings.TrimSpace(string(ar.Comment)), "harness: ")
			if !ok {
				t.Fatalf("fixture comment must be \"harness: <name>\", got %q", ar.Comment)
			}
			var in []files.File
			want := map[string]string{}
			for _, f := range ar.Files {
				if rest, ok := strings.CutPrefix(f.Name, "in/"); ok {
					in = append(in, files.File{Path: rest, Data: f.Data})
				} else if rest, ok := strings.CutPrefix(f.Name, "want/"); ok {
					want[rest] = string(f.Data)
				} else {
					t.Fatalf("fixture file %q must be under in/ or want/", f.Name)
				}
			}
			pkg, err := plugin.Load("pkg", in)
			if err != nil {
				t.Fatalf("loading package: %v", err)
			}
			rendered, err := harness.Render(harness.Name(name), pkg)
			if err != nil {
				t.Fatalf("rendering: %v", err)
			}
			got := map[string]string{}
			for _, f := range rendered {
				if _, dup := got[f.Path]; dup {
					t.Errorf("rendered %s twice", f.Path)
				}
				got[f.Path] = string(f.Data)
			}
			for _, p := range sortedKeys(want) {
				if g, ok := got[p]; !ok {
					t.Errorf("missing %s", p)
				} else if g != want[p] {
					t.Errorf("%s differs:\n--- got ---\n%s--- want ---\n%s", p, g, want[p])
				}
			}
			for _, p := range sortedKeys(got) {
				if _, ok := want[p]; !ok {
					t.Errorf("unexpected %s:\n%s", p, got[p])
				}
			}
		})
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// TestRenderTolerantFrontmatter checks agent files written by other editors
// (Windows line endings, a byte-order mark, no final newline, an empty
// prompt) render the same as a plain one.
func TestRenderTolerantFrontmatter(t *testing.T) {
	want := "---\nname: helper\ndescription: Helps\n---\n"
	cases := map[string]string{
		"crlf":               "---\r\nname: helper\r\ndescription: Helps\r\n---\r\n",
		"bom":                "\uFEFF---\nname: helper\ndescription: Helps\n---\n",
		"no final newline":   "---\nname: helper\ndescription: Helps\n---",
		"plain empty prompt": "---\nname: helper\ndescription: Helps\n---\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			pkg, err := plugin.Load("pkg", []files.File{
				{Path: "pluck.yaml", Data: []byte("name: pkg\ndescription: P\n")},
				{Path: "agents/helper.md", Data: []byte(src)},
			})
			if err != nil {
				t.Fatalf("loading: %v", err)
			}
			for _, h := range harness.Names {
				rendered, err := harness.Render(h, pkg)
				if err != nil {
					t.Fatalf("%s: %v", h, err)
				}
				if got := string(rendered[0].Data); got != want {
					t.Errorf("%s rendered:\n%q\nwant:\n%q", h, got, want)
				}
			}
		})
	}
}

// TestRenderEveryToolWord checks every harness can render every word of the
// neutral tool vocabulary, so a new word can't be silently dropped.
func TestRenderEveryToolWord(t *testing.T) {
	for _, word := range plugin.ToolWords {
		src := "---\nname: a\ndescription: A\ntools: [" + word + "]\n---\n"
		pkg, err := plugin.Load("pkg", []files.File{
			{Path: "pluck.yaml", Data: []byte("name: pkg\ndescription: P\n")},
			{Path: "agents/a.md", Data: []byte(src)},
		})
		if err != nil {
			t.Fatalf("%s: loading: %v", word, err)
		}
		for _, h := range harness.Names {
			rendered, err := harness.Render(h, pkg)
			if err != nil {
				t.Errorf("%s cannot render tool %q: %v", h, word, err)
				continue
			}
			if !strings.Contains(string(rendered[0].Data), "tools: [") {
				t.Errorf("%s dropped tool %q:\n%s", h, word, rendered[0].Data)
			}
		}
	}
}

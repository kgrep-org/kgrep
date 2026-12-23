package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hbelmiro/kgrep/cmd"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// repoRoot returns the repository root (the directory containing go.mod).
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found in any parent directory")
		}
		dir = parent
	}
}

const (
	pluginJSONPath      = ".claude-plugin/plugin.json"
	marketplaceJSONPath = ".claude-plugin/marketplace.json"
	skillDir            = "skills/kgrep"
	skillMD             = "skills/kgrep/SKILL.md"
	artifactPath        = "skills/kgrep/artifact.json"
)

func TestPluginJSON(t *testing.T) {
	var plugin struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Version     string `json:"version"`
	}
	loadJSON(t, filepath.Join(repoRoot(t), pluginJSONPath), &plugin)
	if plugin.Name != "kgrep" {
		t.Errorf("plugin.json name = %q, want %q", plugin.Name, "kgrep")
	}
	if strings.TrimSpace(plugin.Description) == "" {
		t.Error("plugin.json description is empty")
	}
	if strings.TrimSpace(plugin.Version) == "" {
		t.Error("plugin.json version is empty")
	}

	var artifact struct {
		Metadata struct {
			Version string `json:"version"`
		} `json:"metadata"`
	}
	loadJSON(t, filepath.Join(repoRoot(t), artifactPath), &artifact)
	if plugin.Version != artifact.Metadata.Version {
		t.Errorf("plugin.json version %q != artifact.json metadata.version %q; both must track the kgrep release version", plugin.Version, artifact.Metadata.Version)
	}
}

func TestMarketplaceJSON(t *testing.T) {
	var marketplace struct {
		Name  string `json:"name"`
		Owner struct {
			Name string `json:"name"`
		} `json:"owner"`
		Plugins []struct {
			Name        string `json:"name"`
			Source      string `json:"source"`
			Description string `json:"description"`
			Version     string `json:"version"`
		} `json:"plugins"`
	}
	loadJSON(t, filepath.Join(repoRoot(t), marketplaceJSONPath), &marketplace)
	if marketplace.Name == "" {
		t.Error("marketplace.json name is empty")
	}
	if strings.TrimSpace(marketplace.Owner.Name) == "" {
		t.Error("marketplace.json owner.name is empty")
	}
	if len(marketplace.Plugins) != 1 {
		t.Fatalf("marketplace.json lists %d plugins, want 1", len(marketplace.Plugins))
	}
	p := marketplace.Plugins[0]
	if p.Name != "kgrep" {
		t.Errorf("marketplace.json plugin name = %q, want %q", p.Name, "kgrep")
	}
	if p.Source != "./" {
		t.Errorf("marketplace.json plugin source = %q, want %q", p.Source, "./")
	}
	if strings.TrimSpace(p.Description) == "" {
		t.Error("marketplace.json plugin description is empty")
	}

	var plugin struct {
		Version string `json:"version"`
	}
	loadJSON(t, filepath.Join(repoRoot(t), pluginJSONPath), &plugin)
	if p.Version != plugin.Version {
		t.Errorf("marketplace.json plugin version %q != plugin.json version %q", p.Version, plugin.Version)
	}
}

func TestSkillFrontmatter(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), skillMD))
	if err != nil {
		t.Fatalf("read SKILL.md: %v", err)
	}
	fm, body := splitFrontmatter(string(raw))
	if fm == "" {
		t.Fatal("SKILL.md has no frontmatter")
	}
	name := frontmatterValue(fm, "name")
	if name != "kgrep" {
		t.Errorf("frontmatter name = %q, want %q", name, "kgrep")
	}
	desc := frontmatterValue(fm, "description")
	if strings.TrimSpace(desc) == "" {
		t.Error("frontmatter description is empty")
	}
	if strings.Contains(fm, "allowed-tools") {
		t.Error("frontmatter must not declare allowed-tools; permission allowlisting is the user's choice")
	}
	if strings.TrimSpace(body) == "" {
		t.Error("SKILL.md body is empty")
	}
}

// TestSkillCommandsMatchCLI extracts every "kgrep <subcommand>" invocation and
// every -f/--flag cited in the SKILL.md body and verifies each exists in the
// actual cobra command tree.
func TestSkillCommandsMatchCLI(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), skillMD))
	if err != nil {
		t.Fatalf("read SKILL.md: %v", err)
	}
	_, body := splitFrontmatter(string(raw))

	root := cmd.RootCmd()

	flagsByCommand := map[string]map[string]bool{}
	collectFlags := func(c *cobra.Command) {
		set := map[string]bool{}
		c.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Shorthand != "" {
				set["-"+f.Shorthand] = true
			}
			set["--"+f.Name] = true
		})
		flagsByCommand[c.Name()] = set
	}
	collectFlags(root)
	for _, c := range root.Commands() {
		collectFlags(c)
	}
	if len(flagsByCommand) < 2 {
		t.Fatal("root command exposes no subcommands")
	}

	// Subcommands cited in code spans (`kgrep logs`) or fenced code blocks.
	codeContent := extractCode(body)
	for _, m := range regexp.MustCompile(`(?:^|\s)kgrep ([a-z]+)\b`).FindAllStringSubmatch(codeContent, -1) {
		if flagsByCommand[m[1]] == nil {
			t.Errorf("SKILL.md cites subcommand %q, not present in kgrep CLI", m[1])
		}
	}

	// Flags cited per code line. A line that names a subcommand ("kgrep logs")
	// sets the current subcommand deterministically; flag-only continuation
	// lines (e.g. "#   -r <resource>") inherit it, so they are validated too.
	flagRe := regexp.MustCompile(`(^|\s)(-[a-zA-Z]|--[a-z-]+)`)
	subRe := regexp.MustCompile(`kgrep ([a-z]+)\b`)
	sub := ""
	for _, line := range strings.Split(codeContent, "\n") {
		if m := subRe.FindStringSubmatch(line); m != nil {
			sub = m[1]
		}
		if sub == "" {
			continue
		}
		for _, m := range flagRe.FindAllStringSubmatch(line, -1) {
			flag := m[2]
			if flag == "-h" || flag == "--help" {
				continue
			}
			if !flagsByCommand[sub][flag] {
				t.Errorf("SKILL.md cites flag %q for %q, not present in kgrep CLI", flag, sub)
			}
		}
	}
}

func TestStriatumArtifactManifest(t *testing.T) {
	var artifact struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
		Metadata   struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"metadata"`
		Spec struct {
			Entrypoint string   `json:"entrypoint"`
			Files      []string `json:"files"`
		} `json:"spec"`
	}
	loadJSON(t, filepath.Join(repoRoot(t), artifactPath), &artifact)
	if artifact.APIVersion != "striatum.dev/v1alpha2" {
		t.Errorf("artifact.json apiVersion = %q, want %q", artifact.APIVersion, "striatum.dev/v1alpha2")
	}
	if artifact.Kind != "Skill" {
		t.Errorf("artifact.json kind = %q, want %q", artifact.Kind, "Skill")
	}
	if artifact.Metadata.Name != "kgrep" {
		t.Errorf("artifact.json metadata.name = %q, want %q (must match plugin.json and SKILL.md)", artifact.Metadata.Name, "kgrep")
	}
	if artifact.Metadata.Version == "" {
		t.Error("artifact.json metadata.version is empty")
	}
	if artifact.Spec.Entrypoint != "SKILL.md" {
		t.Errorf("artifact.json entrypoint = %q, want %q", artifact.Spec.Entrypoint, "SKILL.md")
	}
	found := false
	for _, f := range artifact.Spec.Files {
		if f == artifact.Spec.Entrypoint {
			found = true
		}
		if _, err := os.Stat(filepath.Join(repoRoot(t), skillDir, f)); err != nil {
			t.Errorf("artifact.json cites file %q: %v", f, err)
		}
	}
	if !found {
		t.Errorf("artifact.json files do not include entrypoint %q", artifact.Spec.Entrypoint)
	}
}

func TestPluginLayout(t *testing.T) {
	root := repoRoot(t)
	// .claude-plugin must be a real directory, not a symlink: the directory
	// submission pipeline does not follow symlinks when reading plugin.json.
	dir := filepath.Join(root, ".claude-plugin")
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatalf("lstat .claude-plugin: %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal(".claude-plugin is a symlink; the plugin directory pipeline requires a real directory")
	}
	for _, f := range []string{"plugin.json", "marketplace.json", "icon.jpg"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf(".claude-plugin/%s missing: %v", f, err)
		}
	}
	// Skill must be discoverable at <plugin-root>/skills/kgrep (the plugin
	// root is the repo root, the directory holding .claude-plugin/).
	if _, err := os.Stat(filepath.Join(root, "skills", "kgrep", "SKILL.md")); err != nil {
		t.Errorf("plugin skill not discoverable at skills/kgrep/SKILL.md: %v", err)
	}
}

func loadJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

// extractCode returns the contents of fenced code blocks plus inline code
// spans, so command scanning only looks at code, not prose.
func extractCode(body string) string {
	var parts []string
	inFence := false
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			parts = append(parts, line)
			continue
		}
		for _, span := range regexp.MustCompile("`[^`]+`").FindAllString(line, -1) {
			parts = append(parts, strings.Trim(span, "`"))
		}
	}
	return strings.Join(parts, "\n")
}

// splitFrontmatter returns the YAML frontmatter and body of a markdown file.
// Tolerates CRLF line endings and a closing --- at EOF without a trailing
// newline; if no valid frontmatter exists, returns ("", content).
func splitFrontmatter(content string) (frontmatter, body string) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	const delim = "---\n"
	if !strings.HasPrefix(normalized, delim) {
		return "", content
	}
	rest := normalized[len(delim):]
	end := strings.Index(rest, "\n---\n")
	if end >= 0 {
		return rest[:end], rest[end+len("\n---\n"):]
	}
	// Closing --- at EOF without trailing newline.
	if strings.HasSuffix(rest, "\n---") {
		return rest[:len(rest)-len("\n---")], ""
	}
	return "", content
}

func frontmatterValue(frontmatter, key string) string {
	for _, line := range strings.Split(frontmatter, "\n") {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return ""
}

func TestSplitFrontmatter(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantFM   string
		wantBody string
	}{
		{
			name:     "standard",
			content:  "---\nname: kgrep\ndescription: d\n---\nbody",
			wantFM:   "name: kgrep\ndescription: d",
			wantBody: "body",
		},
		{
			name:     "CRLF line endings",
			content:  "---\r\nname: kgrep\r\ndescription: d\r\n---\r\nbody",
			wantFM:   "name: kgrep\ndescription: d",
			wantBody: "body",
		},
		{
			name:    "closing delimiter at EOF without trailing newline",
			content: "---\nname: kgrep\n---",
			wantFM:  "name: kgrep",
		},
		{
			name:     "no frontmatter",
			content:  "# body only",
			wantBody: "# body only",
		},
		{
			name:     "unclosed frontmatter",
			content:  "---\nname: kgrep\nbody",
			wantBody: "---\nname: kgrep\nbody",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, body := splitFrontmatter(tt.content)
			if fm != tt.wantFM {
				t.Errorf("frontmatter = %q, want %q", fm, tt.wantFM)
			}
			if body != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
		})
	}
}

func TestExtractCode(t *testing.T) {
	body := "Prose with `kgrep logs` span.\n\n```sh\nkgrep logs -n ns\n#   -r <resource>\n```\n\nMore prose.\n"
	code := extractCode(body)
	if !strings.Contains(code, "kgrep logs") || !strings.Contains(code, "-r <resource>") {
		t.Errorf("extractCode = %q, missing code content", code)
	}
	if strings.Contains(code, "Prose") || strings.Contains(code, "More prose") {
		t.Errorf("extractCode = %q, contains prose", code)
	}
}

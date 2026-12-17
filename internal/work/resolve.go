package work

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Store scopes for the store_scope key of config.yaml.
const (
	ScopeRepo     = "repo"     // one store per repository, shared by every worktree (default)
	ScopeWorktree = "worktree" // one store per checkout, as before v0.7
)

// How a store path was chosen.
const (
	SourceExplicit = "explicit" // --store or $WORK_STORE, used verbatim
	SourceShared   = "shared"   // a linked worktree redirected to the main worktree's store
	SourceLocal    = "local"    // .work in the working directory
)

// Resolution says which store a command works on and why.
type Resolution struct {
	Path      string `json:"path"`
	Source    string `json:"source"`
	Reason    string `json:"reason,omitempty"`        // why the source is not shared, for local
	Main      string `json:"main_worktree,omitempty"` // main worktree, when in a git repo with one
	Worktree  string `json:"worktree,omitempty"`      // this checkout's top level, when in a git repo
	Worktrees int    `json:"worktrees,omitempty"`     // worktrees of the repo, when in a git repo
}

// Redirected reports whether the store is not the checkout's own .work.
func (r Resolution) Redirected() bool { return r.Source == SourceShared }

// ResolveStore picks the store for a command run in cwd.
//
//  1. explicit (--store / $WORK_STORE) is used verbatim and git is not asked.
//  2. In a linked git worktree the store is the main worktree's .work,
//     unless store_scope is worktree.
//  3. Anywhere else (not a git repo, the main worktree, a bare repo, or git
//     missing) it is .work, relative to cwd as before.
//
// store_scope is read before the store is chosen: the checkout's own
// .work/config.yaml wins when it sets the key, else the main worktree's.
// Unknown values are ignored here and rejected when the config is loaded.
func ResolveStore(cwd, explicit string) Resolution {
	if explicit != "" {
		return Resolution{Path: explicit, Source: SourceExplicit}
	}
	local := Resolution{Path: DefaultStoreDir, Source: SourceLocal, Reason: "not a git repository"}
	g, ok := gitLayout(cwd)
	if !ok {
		return local
	}
	local.Worktree, local.Main, local.Worktrees = g.top, g.main, g.count
	if g.main == "" {
		local.Reason = "no main worktree"
		return local
	}
	if !g.linked {
		local.Reason = "main worktree"
		return local
	}
	shared := filepath.Join(g.main, DefaultStoreDir)
	scope := readScope(filepath.Join(g.top, DefaultStoreDir, "config.yaml"))
	if scope == "" {
		scope = readScope(filepath.Join(shared, "config.yaml"))
	}
	if scope == ScopeWorktree {
		local.Reason = "store_scope: worktree"
		return local
	}
	r := local
	r.Path, r.Source, r.Reason = shared, SourceShared, ""
	return r
}

type gitInfo struct {
	top    string
	main   string
	count  int
	linked bool
}

// gitLayout asks git about the checkout containing cwd.
func gitLayout(cwd string) (gitInfo, bool) {
	out, err := gitOut(cwd, "rev-parse", "--git-dir", "--git-common-dir", "--show-toplevel")
	if err != nil {
		return gitInfo{}, false
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 3 {
		return gitInfo{}, false
	}
	g := gitInfo{top: realPath(cwd, lines[2])}
	g.linked = realPath(cwd, lines[0]) != realPath(cwd, lines[1])
	if wt, err := gitOut(cwd, "worktree", "list", "--porcelain"); err == nil {
		g.main, g.count = parseWorktrees(wt)
		if g.main != "" {
			g.main = realPath(cwd, g.main)
		}
	}
	return g, true
}

// parseWorktrees returns the main worktree (the first entry, "" when the
// repository is bare) and how many live worktrees there are.
func parseWorktrees(porcelain string) (string, int) {
	main, count := "", 0
	for i, block := range strings.Split(strings.TrimSpace(porcelain), "\n\n") {
		var path string
		bare, prunable := false, false
		for _, l := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(l, "worktree "):
				path = strings.TrimPrefix(l, "worktree ")
			case l == "bare":
				bare = true
			case strings.HasPrefix(l, "prunable"):
				prunable = true
			}
		}
		if path == "" {
			continue
		}
		if i == 0 && !bare {
			main = path
		}
		if !bare && !prunable {
			count++
		}
	}
	return main, count
}

func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	return string(out), err
}

// realPath makes p absolute against base and resolves symlinks, so paths
// git prints in different forms compare equal.
func realPath(base, p string) string {
	p = strings.TrimSpace(p)
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// readScope returns store_scope from a config.yaml, "" when the file or key
// is missing or unreadable.
func readScope(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var c struct {
		Scope string `yaml:"store_scope"`
	}
	if yaml.Unmarshal(data, &c) != nil {
		return ""
	}
	return c.Scope
}

var itemFile = regexp.MustCompile(`^(W-\d{4,})\.yaml$`)

// LocalItemIDs lists the item ids in the store at dir, whether or not another
// store also has them.
func LocalItemIDs(dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, "items"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if m := itemFile.FindStringSubmatch(e.Name()); m != nil {
			ids = append(ids, m[1])
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// ForkedIDs lists item ids present in the store at fork but missing from the
// store at shared: a copy of the store that a worktree made on its own.
func ForkedIDs(fork, shared string) ([]string, error) {
	ids, err := LocalItemIDs(fork)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, id := range ids {
		if _, err := os.Stat(filepath.Join(shared, "items", id+".yaml")); os.IsNotExist(err) {
			missing = append(missing, id)
		}
	}
	return missing, nil
}

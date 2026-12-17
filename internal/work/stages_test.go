package work

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const eightStages = `
board:
  stages:
    - {name: "done", when: ["status=done|cancelled"]}
    - {name: "owner", when: ["blocked_on=owner"]}
    - {name: "signoff", when: ["gate=signoff"]}
    - {name: "stuck", when: ["status=blocked"]}
    - {name: "merge", when: ["gate=merge"]}
    - {name: "fire", when: ["gate=fire|readback"]}
    - {name: "going", when: ["status=active"]}
    - {name: "later", when: []}
`

func loadCfg(t *testing.T, body string) Config {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte("version: 2\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func stageNames(cfg Config, it *Item) string {
	st, _ := parseStages(cfg.Board.Stages)
	n, _ := stageOf(st, it)
	return n
}

func TestStagesFirstMatchWins(t *testing.T) {
	cfg := loadCfg(t, eightStages)
	cases := []struct {
		want string
		kv   []string
	}{
		{"owner", []string{"status", "blocked", "blocked_on", "owner"}},
		{"stuck", []string{"status", "blocked", "blocked_on", "vendor"}},
		{"signoff", []string{"status", "active", "gate", "signoff"}},
		{"merge", []string{"status", "ready", "gate", "merge"}},
		{"fire", []string{"status", "ready", "gate", "readback"}},
		{"going", []string{"status", "active"}},
		{"later", []string{"status", "ready"}},
		{"done", []string{"status", "done", "gate", "merge"}},
	}
	for _, c := range cases {
		it := boardItem(t, "W-0001", append([]string{"title", "x"}, c.kv...)...)
		if got := stageNames(cfg, it); got != c.want {
			t.Errorf("%v: stage %q, want %q", c.kv, got, c.want)
		}
	}
}

func TestStageUnmatchedBucket(t *testing.T) {
	cfg := loadCfg(t, "board:\n  group_by: stage\n  stages:\n    - {name: going, when: [\"status=active\"]}\n")
	items := []*Item{
		boardItem(t, "W-0001", "title", "a", "status", "active"),
		boardItem(t, "W-0002", "title", "b", "status", "ready"),
	}
	out := string(RenderBoard(cfg, items, boardNow))
	if !strings.Contains(out, "<h2>going (1)</h2>") || !strings.Contains(out, "<h2>unmatched (1)</h2>") {
		t.Fatalf("want going and unmatched sections:\n%s", out)
	}
	if strings.Index(out, "<h2>going") > strings.Index(out, "<h2>unmatched") {
		t.Error("unmatched must be last")
	}
	if n := cfg.UnmatchedCount(items); n != 1 {
		t.Errorf("UnmatchedCount = %d, want 1", n)
	}
	cfg.Board.Only = []string{"going"}
	out = string(RenderBoard(cfg, items, boardNow))
	if strings.Contains(out, "unmatched") || strings.Contains(out, "W-0002") {
		t.Error("only must hide the unmatched bucket")
	}
	if cfg.UnmatchedCount(items) != 1 {
		t.Error("the unmatched count ignores only")
	}
}

func TestStageGroupOrderIsDeclarationOrder(t *testing.T) {
	cfg := loadCfg(t, "board:\n  group_by: stage\n  stages:\n    - {name: zeta, when: [\"status=active\"]}\n    - {name: alpha, when: []}\n")
	out := render(cfg,
		boardItem(t, "W-0001", "title", "a", "status", "ready"),
		boardItem(t, "W-0002", "title", "b", "status", "active"),
	)
	if strings.Index(out, "<h2>zeta") < 0 || strings.Index(out, "<h2>zeta") > strings.Index(out, "<h2>alpha") {
		t.Errorf("want zeta before alpha:\n%s", out)
	}
}

func TestStageColumn(t *testing.T) {
	cfg := loadCfg(t, "board:\n  columns: [id, stage]\n  stages:\n    - {name: going, when: [\"status=active\"]}\n")
	out := render(cfg, boardItem(t, "W-0001", "title", "a", "status", "active"), boardItem(t, "W-0002", "title", "b", "status", "ready"))
	if !strings.Contains(out, "<td>going</td>") || !strings.Contains(out, "<td>unmatched</td>") {
		t.Errorf("stage column missing:\n%s", out)
	}
}

func TestGroupByFallbackAndOnly(t *testing.T) {
	cfg := loadCfg(t, "board:\n  group_by: [mvp, epic]\n")
	items := []*Item{
		boardItem(t, "W-0001", "title", "a", "status", "ready", "mvp", "m1", "epic", "e1"),
		boardItem(t, "W-0002", "title", "b", "status", "ready", "epic", "e1"),
		boardItem(t, "W-0003", "title", "c", "status", "ready"),
		boardItem(t, "W-0004", "title", "d", "status", "ready", "epic", "e2"),
	}
	out := render(cfg, items...)
	for _, want := range []string{"<h2>m1 (1)</h2>", "<h2>e1 (1)</h2>", "<h2>e2 (1)</h2>", "<h2>No mvp / epic (1)</h2>"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	cfg.Board.Only = []string{"e2", "m1"}
	out = render(cfg, items...)
	if strings.Index(out, "<h2>e2") > strings.Index(out, "<h2>m1") || strings.Index(out, "<h2>e2") < 0 {
		t.Errorf("only order not applied:\n%s", out)
	}
	if strings.Contains(out, "e1") || strings.Contains(out, "W-0003") {
		t.Errorf("groups outside only rendered:\n%s", out)
	}
}

func TestOnlyWinsOverFirst(t *testing.T) {
	cfg := Config{Board: Board{GroupBy: "area", First: []string{"a"}, Only: []string{"b", "a"}}}
	out := render(cfg,
		boardItem(t, "W-0001", "title", "x", "status", "ready", "area", "a"),
		boardItem(t, "W-0002", "title", "y", "status", "ready", "area", "b"),
		boardItem(t, "W-0003", "title", "z", "status", "ready", "area", "c"),
	)
	if strings.Index(out, "<h2>b") > strings.Index(out, "<h2>a") || strings.Contains(out, "<h2>c") {
		t.Errorf("only must fix order and filter:\n%s", out)
	}
}

func TestScalarGroupByUnchanged(t *testing.T) {
	cfg := loadCfg(t, "board:\n  group_by: area\n")
	if cfg.Board.GroupBy != "area" || len(cfg.Board.groupFields()) != 1 {
		t.Fatalf("scalar group_by = %+v", cfg.Board)
	}
}

func TestStageConfigErrors(t *testing.T) {
	cases := map[string]string{
		"fields.stage":       "fields:\n  stage: {type: line}\nboard:\n  stages:\n    - {name: a, when: []}\n",
		"stages[0] (a)":      "board:\n  stages:\n    - {name: a, when: [\"nonsense\"]}\n",
		"duplicate":          "board:\n  stages:\n    - {name: a}\n    - {name: a}\n",
		"group_by must be a": "board:\n  group_by: {x: y}\n",
	}
	for want, body := range cases {
		p := filepath.Join(t.TempDir(), "config.yaml")
		os.WriteFile(p, []byte("version: 2\n"+body), 0o644)
		_, err := LoadConfig(p)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", want, err)
		}
	}
	// fields.stage alone is a plain field, fine.
	loadCfg(t, "fields:\n  stage: {type: line}\nboard:\n  group_by: stage\n")
}

func TestRenderBoardBadStageDoesNotPanic(t *testing.T) {
	cfg := Config{Board: Board{Stages: []Stage{{Name: "a", When: []string{"???"}}}}}
	out := render(cfg, boardItem(t, "W-0001", "title", "x", "status", "ready"))
	if !strings.Contains(out, "board.stages[0] (a)") {
		t.Errorf("want a warning naming the stage:\n%s", out)
	}
}

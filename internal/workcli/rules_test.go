package workcli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRuleSeverityWarn(t *testing.T) {
	store := newStore(t)
	writeFile(t, filepath.Join(store, "config.yaml"), `version: 1
rules:
  - when: [status=done]
    require: [evidence!=]
    message: done needs evidence
    severity: warn
  - when: [status=active]
    require: [claimant!=]
    message: active needs a claim
`)
	mustRun(t, store, "new", "a")
	mustRun(t, store, "done", "W-0001", "finished") // warn rule does not block the write
	out := mustRun(t, store, "check").stdout
	if !strings.Contains(out, "warning: W-0001: done needs evidence") || !strings.Contains(out, "(1 warnings)") {
		t.Errorf("check = %s", out)
	}
	// an error rule (the default) still blocks the write
	mustRun(t, store, "new", "b")
	if r := run(t, store, "set", "W-0002", "status=active"); r.code == 0 {
		t.Error("error rule did not block the write")
	}
}

func TestRuleSeverityInvalid(t *testing.T) {
	store := newStore(t)
	writeFile(t, filepath.Join(store, "config.yaml"), "version: 1\nrules:\n  - when: [status=done]\n    require: [evidence!=]\n    severity: fatal\n")
	if r := run(t, store, "check"); r.code == 0 || !strings.Contains(r.stderr, "severity") {
		t.Errorf("check = %+v", r)
	}
}

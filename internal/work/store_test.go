package work

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T, config string) *Store {
	t.Helper()
	s := New(filepath.Join(t.TempDir(), ".work"))
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	if config != "" {
		if err := os.WriteFile(s.configPath(), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return at })
	return s
}

func mustCreate(t *testing.T, s *Store, title string, assign ...string) *Item {
	t.Helper()
	it, err := s.Create(title, Write{Assign: assign, Actor: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestCreateNumbersFromHighestFile(t *testing.T) {
	s := newStore(t, "")
	if err := os.WriteFile(s.ItemPath("W-0041"), []byte("id: W-0041\ntitle: old\nstatus: done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if it := mustCreate(t, s, "next"); it.ID != "W-0042" {
		t.Fatalf("id = %s, want W-0042", it.ID)
	}
}

func TestUnknownFieldAndManagedFieldRefused(t *testing.T) {
	s := newStore(t, "")
	it := mustCreate(t, s, "a")
	if _, err := s.Update(it.ID, Write{Assign: []string{"bogus=1"}}, nil); err == nil || !strings.Contains(err.Error(), "unknown field bogus") {
		t.Fatalf("bogus: %v", err)
	}
	if _, err := s.Update(it.ID, Write{Assign: []string{"completed_at=x"}}, nil); err == nil {
		t.Fatal("managed field accepted")
	}
}

func TestDeclaredFieldsAndRules(t *testing.T) {
	s := newStore(t, `version: 1
fields:
  epic: {type: enum, values: [api, web], required: true}
rules:
  - when: [blocked_on=owner]
    require: [ask!=]
    message: owner waits need an ask
`)
	if _, err := s.Create("x", Write{}); err == nil || !strings.Contains(err.Error(), "epic is required") {
		t.Fatalf("required: %v", err)
	}
	if _, err := s.Create("x", Write{Assign: []string{"epic=cli"}}); err == nil {
		t.Fatal("enum value outside values accepted")
	}
	it := mustCreate(t, s, "x", "epic=api")
	if _, err := s.Update(it.ID, Write{Assign: []string{"blocked_on=owner"}}, nil); err == nil || !strings.Contains(err.Error(), "owner waits need an ask") {
		t.Fatalf("rule: %v", err)
	}
	got, err := s.Update(it.ID, Write{Assign: []string{"blocked_on=owner", "ask=merge?"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("blocked_since") == "" {
		t.Fatal("blocked_since not stamped")
	}
	got, _ = s.Update(it.ID, Write{Assign: []string{"blocked_on=", "ask="}}, nil)
	if got.Doc.Has("blocked_since") {
		t.Fatal("blocked_since kept after unblock")
	}
}

func TestParentMustExist(t *testing.T) {
	s := newStore(t, "")
	if _, err := s.Create("x", Write{Assign: []string{"parent=W-0099"}}); err == nil {
		t.Fatal("dangling parent accepted")
	}
}

func TestClaimBlocksOthersUntilExpiry(t *testing.T) {
	s := newStore(t, "")
	it := mustCreate(t, s, "x")
	if _, err := s.Claim(it.ID, "alice", time.Hour, Write{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Done(it.ID, "", Write{Actor: "bob"}); !errors.Is(err, ErrClaimed) {
		t.Fatalf("bob done: %v", err)
	}
	if _, err := s.Claim(it.ID, "bob", 0, Write{}); !errors.Is(err, ErrClaimed) {
		t.Fatalf("bob claim: %v", err)
	}
	if _, err := s.Release(it.ID, Write{Actor: "bob"}); !errors.Is(err, ErrClaimed) {
		t.Fatalf("bob release: %v", err)
	}
	if _, err := s.Update(it.ID, Write{Actor: "bob", Force: true, Assign: []string{"next=take over"}}, nil); err != nil {
		t.Fatalf("forced: %v", err)
	}
	later := s.now().Add(2 * time.Hour)
	s.SetClock(func() time.Time { return later })
	if _, err := s.Claim(it.ID, "bob", 0, Write{}); err != nil {
		t.Fatalf("expired claim still blocks: %v", err)
	}
	got, _ := s.Get(it.ID)
	if got.Get("claimant") != "bob" || got.Doc.Has("claim_until") {
		t.Fatalf("claim = %q until %q", got.Get("claimant"), got.Get("claim_until"))
	}
}

func TestDoneRefusesCancelled(t *testing.T) {
	s := newStore(t, "")
	it := mustCreate(t, s, "x", "status=cancelled")
	if _, err := s.Done(it.ID, "r", Write{}); err == nil {
		t.Fatal("done on cancelled accepted")
	}
	got, err := s.Done(mustCreate(t, s, "y").ID, "shipped", Write{})
	if err != nil || got.Get("completed_at") == "" || got.Get("result") != "shipped" {
		t.Fatalf("done: %v %v", err, got)
	}
}

func TestAskAnswer(t *testing.T) {
	s := newStore(t, "")
	it := mustCreate(t, s, "x")
	got, err := s.Ask(it.ID, "", "merge now?", []string{"merge", "wait"}, Write{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status() != "blocked" || got.Get("blocked_on") != "owner" || got.Get("blocked_since") == "" {
		t.Fatalf("after ask: %s %s", got.Status(), got.Get("blocked_on"))
	}
	got, err = s.Answer(it.ID, "2", Write{Actor: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status() != "active" || got.Doc.Has("ask") || got.Doc.Has("blocked_on") {
		t.Fatalf("after answer: %s", got.Status())
	}
	data, _ := os.ReadFile(got.Path)
	for _, want := range []string{"answer: wait", "ask: merge now?", "by: owner"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("answers missing %q:\n%s", want, data)
		}
	}
	if _, err := s.Answer(it.ID, "again", Write{}); err == nil {
		t.Fatal("answer without an open ask accepted")
	}
}

func TestBrokenFileSkippedAndChecked(t *testing.T) {
	s := newStore(t, "")
	mustCreate(t, s, "ok")
	if err := os.WriteFile(s.ItemPath("W-0002"), []byte("title: [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, bad, err := s.Items()
	if err != nil || len(items) != 1 || len(bad) != 1 {
		t.Fatalf("items=%d bad=%d err=%v", len(items), len(bad), err)
	}
	problems, err := s.Check()
	if err != nil || len(problems) != 1 || problems[0].Warning {
		t.Fatalf("check: %v %+v", err, problems)
	}
	// A broken neighbour does not stop writes to good items.
	if _, err := s.Update("W-0001", Write{Assign: []string{"next=go"}}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestLockTimesOutWhileHeld(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the lock timeout")
	}
	s := newStore(t, "")
	it := mustCreate(t, s, "x")
	release := make(chan struct{})
	held := make(chan struct{})
	go func() {
		_ = s.locked(func() error { close(held); <-release; return nil })
	}()
	<-held
	_, err := s.Update(it.ID, Write{Assign: []string{"next=x"}}, nil)
	close(release)
	if !errors.Is(err, ErrStoreLocked) {
		t.Fatalf("err = %v, want ErrStoreLocked", err)
	}
	// A leftover lock file from a dead process does not block.
	if _, err := s.Update(it.ID, Write{Assign: []string{"next=y"}}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateOldStore(t *testing.T) {
	s := newStore(t, "version: 1\ncreated_at: 2026-10-28T09:34:29Z\ncounters:\n  last_work: 1\n")
	write := func(rel, body string) {
		p := filepath.Join(s.root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("items/W-0001.yaml", "id: W-0001\ntitle: old # note\nstatus: active\n")
	write("inbox/IN-0001.yaml", "id: IN-0001\ntitle: idea\nstatus: open\nbody: raw\n")
	write("inbox/IN-0002.yaml", "id: IN-0002\ntitle: done idea\nstatus: accepted\n")
	write("leases/W-0001.yaml", "id: W-0001\nactor:\n  id: alice\nexpires_at: 2026-12-14T13:00:00Z\n")
	write("types/research/type.yaml", "name: research\n")
	res, err := s.Migrate(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Changes) != 8 {
		t.Fatalf("changes = %v", res.Changes)
	}
	for _, dir := range []string{"inbox", "leases", "types"} {
		if _, err := os.Stat(filepath.Join(s.root, dir)); !os.IsNotExist(err) {
			t.Fatalf("%s/ still there after migrate: %v", dir, err)
		}
	}
	w1, _ := s.Get("W-0001")
	if w1.Get("claimant") != "alice" || w1.Get("schema_version") == "" || !strings.Contains(string(mustBytes(w1.Doc)), "old # note") {
		t.Fatalf("W-0001 after migrate:\n%s", mustBytes(w1.Doc))
	}
	w2, err := s.Get("W-0002")
	if err != nil || w2.Get("source_inbox_id") != "IN-0001" || w2.Get("description") != "raw" {
		t.Fatalf("W-0002: %v", err)
	}
	again, err := s.Migrate(false)
	if err != nil || len(again.Changes) != 0 {
		t.Fatalf("second migrate: %v %v", err, again.Changes)
	}
	cfg, _ := os.ReadFile(s.configPath())
	if strings.Contains(string(cfg), "counters") {
		t.Fatalf("config still has counters:\n%s", cfg)
	}
}

func TestMigrateKeepsLegacyDirsWithUnreadableEntry(t *testing.T) {
	s := newStore(t, "version: 1\n")
	p := filepath.Join(s.root, "inbox", "IN-0001.yaml")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("id: [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dry, err := s.Migrate(true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Migrate(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("unreadable inbox entry removed: %v (dry run said %v)", err, dry.Changes)
	}
	for _, ch := range dry.Changes {
		if strings.HasPrefix(ch, "removed ") {
			t.Fatalf("dry run plans a removal despite an unreadable entry: %v", dry.Changes)
		}
	}
}

func TestShortFieldRules(t *testing.T) {
	s := newStore(t, `version: 1
fields:
  short: {required: true, width: 17, pattern: '^[^·]+·[^·]+$', fixed: true}
`)
	w := Write{Actor: "a"}
	if _, err := s.Create("no short", w); err == nil {
		t.Fatal("create without short should fail")
	}
	if _, err := s.Create("bad", Write{Actor: "a", Assign: []string{"short=没有点"}}); err == nil {
		t.Fatal("short without · should fail")
	}
	if _, err := s.Create("long", Write{Actor: "a", Assign: []string{"short=一二三四五·六七八九"}}); err == nil {
		t.Fatal("10-character short should fail")
	}
	it, err := s.Create("ok", Write{Actor: "a", Assign: []string{"short=看板·造数"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(it.ID, Write{Actor: "a", Assign: []string{"short=看板·别名"}}, nil); err == nil {
		t.Fatal("changing a fixed short should need --force")
	}
	if _, err := s.Update(it.ID, Write{Actor: "a", Assign: []string{"next=x"}}, nil); err != nil {
		t.Fatalf("other writes must still work: %v", err)
	}
	if _, err := s.Update(it.ID, Write{Actor: "a", Force: true, Assign: []string{"short=看板·别名"}}, nil); err != nil {
		t.Fatalf("--force should change it: %v", err)
	}
}

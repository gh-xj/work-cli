package work

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestInitCreatesLocalFirstLayout(t *testing.T) {
	store := newTestStore(t)

	if err := store.Init(); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if err := store.Init(); err != nil {
		t.Fatalf("second Init() error = %v", err)
	}

	for _, rel := range []string{
		".gitignore",
		"config.yaml",
		"inbox",
		"items",
		"types",
		"types/research/type.yaml",
		"types/research/policy.md",
		"types/research/scaffold/README.md",
		"types/research/scaffold/RULES.md",
		"types/research/scaffold/notes.md",
		"types/research/scaffold/findings.md",
		"types/research/scaffold/raw/.keep",
		"types/research/scaffold/pages/.keep",
	} {
		if _, err := os.Stat(filepath.Join(store.Root(), rel)); err != nil {
			t.Fatalf("expected %s to exist: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(store.Root(), "spaces")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected spaces to be created lazily, got %v", err)
	}
	gitignore, err := os.ReadFile(filepath.Join(store.Root(), ".gitignore"))
	if err != nil {
		t.Fatalf("read .work/.gitignore: %v", err)
	}
	if !bytes.Contains(gitignore, []byte(".lock")) || !bytes.Contains(gitignore, []byte(".*.tmp")) {
		t.Fatalf("expected .work/.gitignore to ignore lock and temp paths, got:\n%s", gitignore)
	}
	readme, err := os.ReadFile(filepath.Join(store.Root(), "types/research/scaffold/README.md"))
	if err != nil {
		t.Fatalf("read research README: %v", err)
	}
	if !bytes.Contains(readme, []byte("Scaffold version: 1")) {
		t.Fatalf("expected research README to include scaffold version, got:\n%s", readme)
	}
	manifest, err := os.ReadFile(filepath.Join(store.Root(), "types", "research", "type.yaml"))
	if err != nil {
		t.Fatalf("read research type manifest: %v", err)
	}
	if !bytes.Contains(manifest, []byte("policy: policy.md")) {
		t.Fatalf("expected research manifest to reference policy.md, got:\n%s", manifest)
	}
}

func TestInitDoesNotOverwriteExistingResearchType(t *testing.T) {
	store := newTestStore(t)
	customPath := filepath.Join(store.Root(), "types", "research", "type.yaml")
	if err := os.MkdirAll(filepath.Dir(customPath), 0o755); err != nil {
		t.Fatalf("mkdir custom research type: %v", err)
	}
	custom := []byte("schema_version: 1\nid: research\ndescription: Custom research\n")
	if err := os.WriteFile(customPath, custom, 0o644); err != nil {
		t.Fatalf("write custom research type: %v", err)
	}

	if err := store.Init(); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	got, err := os.ReadFile(customPath)
	if err != nil {
		t.Fatalf("read custom research type: %v", err)
	}
	if !bytes.Equal(got, custom) {
		t.Fatalf("expected Init not to overwrite custom research type, got:\n%s", got)
	}
}

func TestAddInboxItemAndListInbox(t *testing.T) {
	store := newInitializedTestStore(t)

	first, err := store.AddInboxItem(InboxItemInput{
		Title:    "Capture deploy issue",
		Body:     "Need to inspect the release logs.",
		Source:   "slack",
		Labels:   []string{"ops"},
		Metadata: map[string]string{"channel": "infra"},
	})
	if err != nil {
		t.Fatalf("AddInboxItem() error = %v", err)
	}
	second, err := store.AddInboxItem(InboxItemInput{Title: "Write migration notes"})
	if err != nil {
		t.Fatalf("AddInboxItem() second error = %v", err)
	}

	if first.ID != "IN-0001" || second.ID != "IN-0002" {
		t.Fatalf("unexpected inbox ids: %s %s", first.ID, second.ID)
	}
	items, err := store.ListInbox()
	if err != nil {
		t.Fatalf("ListInbox() error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 inbox items, got %d", len(items))
	}
	if items[0].ID != "IN-0001" || items[1].ID != "IN-0002" {
		t.Fatalf("expected sorted inbox ids, got %#v", []string{items[0].ID, items[1].ID})
	}

	content, err := os.ReadFile(filepath.Join(store.Root(), "inbox", "IN-0001.yaml"))
	if err != nil {
		t.Fatalf("read inbox yaml: %v", err)
	}
	if !bytes.Contains(content, []byte("id: IN-0001")) || !bytes.Contains(content, []byte("source: slack")) {
		t.Fatalf("expected inbox YAML to contain stored fields, got:\n%s", content)
	}
	if !bytes.Contains(content, []byte("schema_version: 1")) {
		t.Fatalf("expected inbox YAML to include schema_version, got:\n%s", content)
	}
}

func TestAcceptInboxItemCreatesWorkItemAndMarksInboxAccepted(t *testing.T) {
	store := newInitializedTestStore(t)
	inbox, err := store.AddInboxItem(InboxItemInput{
		Title:  "Triage flaky test",
		Body:   "The scaffold init test flakes on CI.",
		Labels: []string{"ci"},
	})
	if err != nil {
		t.Fatalf("AddInboxItem() error = %v", err)
	}

	item, err := store.AcceptInboxItem(inbox.ID, AcceptInboxOptions{
		Priority: "high",
		Area:     "ci",
		Labels:   []string{"test"},
		Metadata: map[string]string{"owner": "platform"},
	})
	if err != nil {
		t.Fatalf("AcceptInboxItem() error = %v", err)
	}
	if item.ID != "W-0001" {
		t.Fatalf("expected W-0001, got %s", item.ID)
	}
	if item.SourceInboxID != "IN-0001" || item.Status != WorkStatusReady || item.Area != "ci" {
		t.Fatalf("unexpected accepted work item: %#v", item)
	}
	if !containsString(item.Labels, "ci") || !containsString(item.Labels, "test") {
		t.Fatalf("expected merged labels, got %#v", item.Labels)
	}

	openInbox, err := store.ListInbox()
	if err != nil {
		t.Fatalf("ListInbox() error = %v", err)
	}
	if len(openInbox) != 0 {
		t.Fatalf("expected accepted inbox item to be hidden, got %#v", openInbox)
	}

	var accepted InboxItem
	if err := readYAMLFile(filepath.Join(store.Root(), "inbox", "IN-0001.yaml"), &accepted); err != nil {
		t.Fatalf("read accepted inbox item: %v", err)
	}
	if accepted.Status != InboxStatusAccepted || accepted.AcceptedAs != "W-0001" || accepted.AcceptedAt == nil {
		t.Fatalf("expected accepted inbox marker, got %#v", accepted)
	}

	got, err := store.GetWorkItem(item.ID)
	if err != nil {
		t.Fatalf("GetWorkItem() error = %v", err)
	}
	if got.ID != item.ID {
		t.Fatalf("expected returned work item %s, got %s", item.ID, got.ID)
	}
	if _, err := os.Stat(filepath.Join(store.Root(), "items", "W-0001.yaml")); err != nil {
		t.Fatalf("expected flat work item file: %v", err)
	}
	workYAML, err := os.ReadFile(filepath.Join(store.Root(), "items", "W-0001.yaml"))
	if err != nil {
		t.Fatalf("read work item yaml: %v", err)
	}
	if !bytes.Contains(workYAML, []byte("schema_version: 1")) {
		t.Fatalf("expected work item YAML to include schema_version, got:\n%s", workYAML)
	}

	if _, err := store.AcceptInboxItem(inbox.ID, AcceptInboxOptions{}); !errors.Is(err, ErrAlreadyAccepted) {
		t.Fatalf("expected ErrAlreadyAccepted, got %v", err)
	}
}

func TestLegacyRecordsWithoutSchemaVersionReadAsV1(t *testing.T) {
	store := newInitializedTestStore(t)
	inboxYAML := []byte("id: IN-0001\ntitle: Legacy inbox\nstatus: open\ncreated_at: 2026-04-29T12:00:00Z\nupdated_at: 2026-04-29T12:00:00Z\n")
	if err := os.WriteFile(filepath.Join(store.Root(), "inbox", "IN-0001.yaml"), inboxYAML, 0o644); err != nil {
		t.Fatalf("write legacy inbox: %v", err)
	}
	workYAML := []byte("id: W-0001\ntitle: Legacy work\nstatus: ready\ncreated_at: 2026-04-29T12:00:00Z\nupdated_at: 2026-04-29T12:00:00Z\n")
	if err := os.WriteFile(filepath.Join(store.Root(), "items", "W-0001.yaml"), workYAML, 0o644); err != nil {
		t.Fatalf("write legacy work item: %v", err)
	}

	inbox, err := store.GetInboxItem("IN-0001")
	if err != nil {
		t.Fatalf("GetInboxItem() legacy error = %v", err)
	}
	if inbox.SchemaVersion != CurrentRecordSchemaVersion {
		t.Fatalf("expected inbox fallback schema version, got %#v", inbox)
	}
	item, err := store.GetWorkItem("W-0001")
	if err != nil {
		t.Fatalf("GetWorkItem() legacy error = %v", err)
	}
	if item.SchemaVersion != CurrentRecordSchemaVersion {
		t.Fatalf("expected work item fallback schema version, got %#v", item)
	}
}

func TestUnsupportedRecordSchemaVersionFailsRead(t *testing.T) {
	store := newInitializedTestStore(t)
	inboxYAML := []byte("schema_version: 99\nid: IN-0001\ntitle: Future inbox\nstatus: open\ncreated_at: 2026-04-29T12:00:00Z\nupdated_at: 2026-04-29T12:00:00Z\n")
	if err := os.WriteFile(filepath.Join(store.Root(), "inbox", "IN-0001.yaml"), inboxYAML, 0o644); err != nil {
		t.Fatalf("write future inbox: %v", err)
	}
	if _, err := store.GetInboxItem("IN-0001"); err == nil || !strings.Contains(err.Error(), "unsupported schema_version 99") {
		t.Fatalf("expected unsupported inbox schema error, got %v", err)
	}

	workYAML := []byte("schema_version: 99\nid: W-0001\ntitle: Future work\nstatus: ready\ncreated_at: 2026-04-29T12:00:00Z\nupdated_at: 2026-04-29T12:00:00Z\n")
	if err := os.WriteFile(filepath.Join(store.Root(), "items", "W-0001.yaml"), workYAML, 0o644); err != nil {
		t.Fatalf("write future work item: %v", err)
	}
	if _, err := store.GetWorkItem("W-0001"); err == nil || !strings.Contains(err.Error(), "unsupported schema_version 99") {
		t.Fatalf("expected unsupported work item schema error, got %v", err)
	}
}

func TestMigrateBackfillsMissingSchemaVersions(t *testing.T) {
	store := newInitializedTestStore(t)
	inboxPath := filepath.Join(store.Root(), "inbox", "IN-0001.yaml")
	legacyInbox := []byte("id: IN-0001\ntitle: Legacy inbox\nstatus: open\ncreated_at: 2026-04-29T12:00:00Z\nupdated_at: 2026-04-29T12:00:00Z\n")
	if err := os.WriteFile(inboxPath, legacyInbox, 0o644); err != nil {
		t.Fatalf("write legacy inbox: %v", err)
	}
	workPath := filepath.Join(store.Root(), "items", "W-0001.yaml")
	legacyWork := []byte("id: W-0001\ntitle: Legacy work\nstatus: ready\ncreated_at: 2026-04-29T12:00:00Z\nupdated_at: 2026-04-29T12:00:00Z\n")
	if err := os.WriteFile(workPath, legacyWork, 0o644); err != nil {
		t.Fatalf("write legacy work item: %v", err)
	}

	dryRun, err := store.Migrate(MigrateInput{DryRun: true})
	if err != nil {
		t.Fatalf("Migrate(dry-run) error = %v", err)
	}
	if !dryRun.DryRun || dryRun.InboxItems.Changed != 1 || dryRun.WorkItems.Changed != 1 || dryRun.Changed() != 2 {
		t.Fatalf("unexpected dry-run result: %#v", dryRun)
	}
	gotInbox, err := os.ReadFile(inboxPath)
	if err != nil {
		t.Fatalf("read dry-run inbox: %v", err)
	}
	if bytes.Contains(gotInbox, []byte("schema_version")) {
		t.Fatalf("dry-run should not write inbox schema_version, got:\n%s", gotInbox)
	}

	applied, err := store.Migrate(MigrateInput{})
	if err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if applied.InboxItems.Changed != 1 || applied.WorkItems.Changed != 1 {
		t.Fatalf("unexpected applied result: %#v", applied)
	}
	gotInbox, err = os.ReadFile(inboxPath)
	if err != nil {
		t.Fatalf("read migrated inbox: %v", err)
	}
	gotWork, err := os.ReadFile(workPath)
	if err != nil {
		t.Fatalf("read migrated work item: %v", err)
	}
	if !bytes.Contains(gotInbox, []byte("schema_version: 1")) || !bytes.Contains(gotWork, []byte("schema_version: 1")) {
		t.Fatalf("expected migrated schema versions, inbox:\n%s\nwork:\n%s", gotInbox, gotWork)
	}

	again, err := store.Migrate(MigrateInput{})
	if err != nil {
		t.Fatalf("Migrate() second error = %v", err)
	}
	if again.Changed() != 0 || again.InboxItems.Scanned != 1 || again.WorkItems.Scanned != 1 {
		t.Fatalf("expected idempotent second migration, got %#v", again)
	}
}

func TestCreateListAndGetWorkItems(t *testing.T) {
	store := newInitializedTestStore(t)

	first, err := store.CreateWorkItem(WorkItemInput{
		Title:       "Implement parser",
		Status:      WorkStatusActive,
		Area:        "cli",
		Labels:      []string{"cli", "parser"},
		Description: "Parse the local work store.",
	})
	if err != nil {
		t.Fatalf("CreateWorkItem() error = %v", err)
	}
	second, err := store.CreateWorkItem(WorkItemInput{
		Title:  "Ship docs",
		Status: WorkStatusDone,
		Area:   "docs",
		Labels: []string{"docs"},
	})
	if err != nil {
		t.Fatalf("CreateWorkItem() second error = %v", err)
	}
	if first.ID != "W-0001" || second.ID != "W-0002" {
		t.Fatalf("unexpected work ids: %s %s", first.ID, second.ID)
	}

	filtered, err := store.ListWorkItems(WorkItemFilter{
		Statuses: []WorkStatus{WorkStatusActive},
		Areas:    []string{"cli"},
		Labels:   []string{"cli"},
		Text:     "parser",
	})
	if err != nil {
		t.Fatalf("ListWorkItems() error = %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != "W-0001" {
		t.Fatalf("expected only W-0001, got %#v", filtered)
	}

	all, err := store.ListWorkItems(WorkItemFilter{})
	if err != nil {
		t.Fatalf("ListWorkItems(all) error = %v", err)
	}
	if len(all) != 2 || all[0].ID != "W-0001" || all[1].ID != "W-0002" {
		t.Fatalf("expected sorted work items, got %#v", all)
	}

	got, err := store.GetWorkItem("W-0002")
	if err != nil {
		t.Fatalf("GetWorkItem(W-0002) error = %v", err)
	}
	if got.ID != "W-0002" || got.Title != "Ship docs" {
		t.Fatalf("unexpected W-0002: %#v", got)
	}
}

func TestClaimWorkItemCreatesLease(t *testing.T) {
	store := newInitializedTestStore(t)
	item, err := store.CreateWorkItem(WorkItemInput{Title: "Claimable work"})
	if err != nil {
		t.Fatalf("CreateWorkItem() error = %v", err)
	}

	lease, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID: item.ID,
		Actor: Actor{
			ID:      "agent:codex:xj-mac",
			Runtime: "codex",
			Model:   "gpt-5.5",
		},
		Session: &Session{ID: "session-1", ThreadID: "thread-1", TurnID: "turn-1"},
		TTL:     time.Hour,
	})
	if err != nil {
		t.Fatalf("ClaimWorkItem() error = %v", err)
	}
	if lease.WorkItemID != item.ID || lease.Actor.Kind != ActorKindAgent || lease.Actor.Runtime != "codex" {
		t.Fatalf("unexpected lease: %#v", lease)
	}
	if lease.Session == nil || lease.Session.ThreadID != "thread-1" {
		t.Fatalf("expected session provenance, got %#v", lease.Session)
	}
	if !lease.ExpiresAt.After(lease.AcquiredAt) {
		t.Fatalf("expected lease expiry after acquisition, got %#v", lease)
	}

	active, ok, err := store.GetWorkLease(item.ID)
	if err != nil {
		t.Fatalf("GetWorkLease() error = %v", err)
	}
	if !ok || active.Actor.ID != lease.Actor.ID {
		t.Fatalf("expected active lease, got ok=%v lease=%#v", ok, active)
	}
	leaseYAML, err := os.ReadFile(filepath.Join(store.Root(), "leases", item.ID+".yaml"))
	if err != nil {
		t.Fatalf("read lease yaml: %v", err)
	}
	if !bytes.Contains(leaseYAML, []byte("work_item_id: "+item.ID)) ||
		!bytes.Contains(leaseYAML, []byte("kind: agent")) ||
		!bytes.Contains(leaseYAML, []byte("thread_id: thread-1")) {
		t.Fatalf("expected lease YAML to contain persisted fields, got:\n%s", leaseYAML)
	}
}

func TestClaimWorkItemRejectsDifferentActorUntilExpired(t *testing.T) {
	store := newInitializedTestStore(t)
	item, err := store.CreateWorkItem(WorkItemInput{Title: "Shared work"})
	if err != nil {
		t.Fatalf("CreateWorkItem() error = %v", err)
	}
	if _, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    item.ID,
		Actor: Actor{ID: "agent:codex:first"},
		TTL:   time.Hour,
	}); err != nil {
		t.Fatalf("ClaimWorkItem(first) error = %v", err)
	}
	if _, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    item.ID,
		Actor: Actor{ID: "agent:codex:second"},
		TTL:   time.Hour,
	}); !errors.Is(err, ErrAlreadyClaimed) {
		t.Fatalf("expected ErrAlreadyClaimed, got %v", err)
	}
}

func TestClaimWorkItemAllowsSameActorRenewalAndExpiredReplacement(t *testing.T) {
	store := newInitializedTestStore(t)
	item, err := store.CreateWorkItem(WorkItemInput{Title: "Renewable work"})
	if err != nil {
		t.Fatalf("CreateWorkItem() error = %v", err)
	}
	first, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    item.ID,
		Actor: Actor{ID: "agent:codex:first"},
		TTL:   time.Hour,
	})
	if err != nil {
		t.Fatalf("ClaimWorkItem(first) error = %v", err)
	}
	second, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    item.ID,
		Actor: Actor{ID: "agent:codex:first"},
		TTL:   time.Hour,
	})
	if err != nil {
		t.Fatalf("ClaimWorkItem(renew) error = %v", err)
	}
	if !second.AcquiredAt.After(first.AcquiredAt) {
		t.Fatalf("expected renewal to refresh acquisition time: first=%s second=%s", first.AcquiredAt, second.AcquiredAt)
	}

	expiring, err := store.CreateWorkItem(WorkItemInput{Title: "Expiring work"})
	if err != nil {
		t.Fatalf("CreateWorkItem(expiring) error = %v", err)
	}
	if _, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    expiring.ID,
		Actor: Actor{ID: "agent:codex:old"},
		TTL:   time.Nanosecond,
	}); err != nil {
		t.Fatalf("ClaimWorkItem(expiring old) error = %v", err)
	}
	replacement, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    expiring.ID,
		Actor: Actor{ID: "agent:codex:new"},
		TTL:   time.Hour,
	})
	if err != nil {
		t.Fatalf("ClaimWorkItem(expired replacement) error = %v", err)
	}
	if replacement.Actor.ID != "agent:codex:new" {
		t.Fatalf("expected replacement actor, got %#v", replacement)
	}
}

func TestClaimWorkItemValidatesInputs(t *testing.T) {
	store := newInitializedTestStore(t)
	item, err := store.CreateWorkItem(WorkItemInput{Title: "Validate claim"})
	if err != nil {
		t.Fatalf("CreateWorkItem() error = %v", err)
	}
	if _, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    "W-9999",
		Actor: Actor{ID: "xj@macbook"},
		TTL:   time.Hour,
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing work item, got %v", err)
	}
	if _, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    item.ID,
		Actor: Actor{},
		TTL:   time.Hour,
	}); err == nil {
		t.Fatalf("expected missing actor error")
	}
	if _, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    item.ID,
		Actor: Actor{ID: "xj@macbook"},
		TTL:   0,
	}); err == nil {
		t.Fatalf("expected ttl validation error")
	}
}

func TestDoneWorkItemMarksDoneReleasesLeaseAndWritesCompletion(t *testing.T) {
	store := newInitializedTestStore(t)
	item, err := store.CreateWorkItem(WorkItemInput{Title: "Complete work"})
	if err != nil {
		t.Fatalf("CreateWorkItem() error = %v", err)
	}
	if _, err := store.ClaimWorkItem(ClaimWorkItemInput{
		ID:    item.ID,
		Actor: Actor{ID: "agent:codex:test"},
		TTL:   time.Hour,
	}); err != nil {
		t.Fatalf("ClaimWorkItem() error = %v", err)
	}

	result, err := store.DoneWorkItem(DoneWorkItemInput{
		ID:       item.ID,
		Summary:  "Implemented and verified.",
		Evidence: []string{"commit abc123", "task verify passed"},
	})
	if err != nil {
		t.Fatalf("DoneWorkItem() error = %v", err)
	}
	if result.Item.Status != WorkStatusDone || result.Item.CompletedAt == nil || !result.LeaseReleased {
		t.Fatalf("unexpected done result: %#v", result)
	}
	if result.CompletionPath == "" {
		t.Fatalf("expected completion path")
	}

	got, err := store.GetWorkItem(item.ID)
	if err != nil {
		t.Fatalf("GetWorkItem() error = %v", err)
	}
	if got.Status != WorkStatusDone || got.CompletedAt == nil {
		t.Fatalf("expected done item with completed_at, got %#v", got)
	}
	if _, ok, err := store.GetWorkLease(item.ID); err != nil || ok {
		t.Fatalf("expected lease released, ok=%v err=%v", ok, err)
	}
	note, err := os.ReadFile(result.CompletionPath)
	if err != nil {
		t.Fatalf("read completion note: %v", err)
	}
	for _, want := range []string{"# Completion", "Implemented and verified.", "commit abc123", "task verify passed"} {
		if !bytes.Contains(note, []byte(want)) {
			t.Fatalf("expected completion note to contain %q, got:\n%s", want, note)
		}
	}
	itemYAML, err := os.ReadFile(filepath.Join(store.Root(), "items", item.ID+".yaml"))
	if err != nil {
		t.Fatalf("read item yaml: %v", err)
	}
	if !bytes.Contains(itemYAML, []byte("status: done")) || !bytes.Contains(itemYAML, []byte("completed_at:")) {
		t.Fatalf("expected item yaml to record done status and completed_at, got:\n%s", itemYAML)
	}
}

func TestDoneWorkItemNoteFailurePreservesItemAndLease(t *testing.T) {
	for _, obstruction := range []string{"space-file", "note-directory"} {
		t.Run(obstruction, func(t *testing.T) {
			store := newInitializedTestStore(t)
			item, err := store.CreateWorkItem(WorkItemInput{Title: "Preserve unfinished work"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.ClaimWorkItem(ClaimWorkItemInput{
				ID: item.ID, Actor: Actor{ID: "test-agent"}, TTL: time.Hour,
			}); err != nil {
				t.Fatal(err)
			}
			paths := []string{store.workItemPath(item.ID), store.workLeasePath(item.ID)}
			before := make([][]byte, len(paths))
			for i, path := range paths {
				before[i], err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
			}
			blockedPath := store.workItemSpacePath(item.ID)
			if obstruction == "note-directory" {
				blockedPath = filepath.Join(blockedPath, "completion.md")
				if err := os.MkdirAll(blockedPath, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(blockedPath, "keep"), []byte("existing content"), 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.MkdirAll(filepath.Dir(blockedPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(blockedPath, []byte("existing file"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			input := DoneWorkItemInput{ID: item.ID, Summary: "Verified completion"}
			if _, err := store.DoneWorkItem(input); err == nil {
				t.Fatal("expected completion note write error")
			}
			for i, path := range paths {
				after, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(before[i], after) {
					t.Fatalf("note failure changed %s", path)
				}
			}
			if err := os.RemoveAll(blockedPath); err != nil {
				t.Fatal(err)
			}
			result, err := store.DoneWorkItem(input)
			if err != nil {
				t.Fatalf("retry after removing obstruction: %v", err)
			}
			if result.Item.Status != WorkStatusDone || !result.LeaseReleased {
				t.Fatalf("unexpected retry result: %#v", result)
			}
			if note, err := os.ReadFile(result.CompletionPath); err != nil || !bytes.Contains(note, []byte(input.Summary)) {
				t.Fatalf("retry completion note = %q, error = %v", note, err)
			}
		})
	}
}

func TestDoneWorkItemWithoutNoteDoesNotNeedSpace(t *testing.T) {
	store := newInitializedTestStore(t)
	item, err := store.CreateWorkItem(WorkItemInput{Title: "Complete without notes"})
	if err != nil {
		t.Fatal(err)
	}
	spacePath := store.workItemSpacePath(item.ID)
	if err := os.MkdirAll(filepath.Dir(spacePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spacePath, []byte("blocked space"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := store.DoneWorkItem(DoneWorkItemInput{ID: item.ID})
	if err != nil {
		t.Fatal(err)
	}
	if result.Item.Status != WorkStatusDone || result.CompletionPath != "" {
		t.Fatalf("unexpected done result: %#v", result)
	}
}

func TestDoneWorkItemValidatesID(t *testing.T) {
	store := newInitializedTestStore(t)
	if _, err := store.DoneWorkItem(DoneWorkItemInput{ID: "missing"}); err == nil {
		t.Fatalf("expected invalid id error")
	}
	if _, err := store.DoneWorkItem(DoneWorkItemInput{ID: "W-9999"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing work item, got %v", err)
	}
}

func TestCreateTypedWorkItemUsesWorkTypeScaffold(t *testing.T) {
	store := newInitializedTestStore(t)

	item, err := store.CreateWorkItem(WorkItemInput{
		Title: "Understand filesystem research",
		Type:  "research",
	})
	if err != nil {
		t.Fatalf("CreateWorkItem() typed error = %v", err)
	}
	if item.ID != "W-0001" || item.Type != "research" {
		t.Fatalf("unexpected typed item: %#v", item)
	}

	for _, rel := range []string{
		"spaces/W-0001/README.md",
		"spaces/W-0001/RULES.md",
		"spaces/W-0001/notes.md",
		"spaces/W-0001/findings.md",
		"spaces/W-0001/raw/.keep",
		"spaces/W-0001/pages/.keep",
	} {
		if _, err := os.Stat(filepath.Join(store.Root(), rel)); err != nil {
			t.Fatalf("expected scaffold path %s: %v", rel, err)
		}
	}
	itemYAML, err := os.ReadFile(filepath.Join(store.Root(), "items", "W-0001.yaml"))
	if err != nil {
		t.Fatalf("read item yaml: %v", err)
	}
	if !bytes.Contains(itemYAML, []byte("type: research")) {
		t.Fatalf("expected item yaml to record work type, got:\n%s", itemYAML)
	}

	if err := os.RemoveAll(filepath.Join(store.Root(), "types", "research")); err != nil {
		t.Fatalf("remove work type: %v", err)
	}
	got, err := store.GetWorkItem("W-0001")
	if err != nil {
		t.Fatalf("GetWorkItem() should not require work type to remain installed: %v", err)
	}
	if got.Type != "research" {
		t.Fatalf("expected persisted type after work type removal, got %#v", got)
	}
}

func TestGetWorkPolicyReadsTypePolicy(t *testing.T) {
	store := newInitializedTestStore(t)

	item, err := store.CreateWorkItem(WorkItemInput{
		Title: "Understand filesystem research",
		Type:  "research",
	})
	if err != nil {
		t.Fatalf("CreateWorkItem() typed error = %v", err)
	}
	policy, ok, err := store.GetWorkPolicy(item.ID)
	if err != nil {
		t.Fatalf("GetWorkPolicy() error = %v", err)
	}
	if !ok {
		t.Fatalf("expected research policy")
	}
	if policy.WorkItemID != item.ID || policy.WorkType != "research" {
		t.Fatalf("unexpected policy identity: %#v", policy)
	}
	if !strings.HasSuffix(policy.Path, filepath.Join("types", "research", "policy.md")) {
		t.Fatalf("unexpected policy path: %s", policy.Path)
	}
	if !bytes.Contains([]byte(policy.Body), []byte("# Research Policy")) {
		t.Fatalf("unexpected policy body:\n%s", policy.Body)
	}
}

func TestGetWorkPolicyReturnsFalseWhenTypeHasNoPolicy(t *testing.T) {
	store := newInitializedTestStore(t)
	typeDir := filepath.Join(store.Root(), "types", "plain")
	if err := os.MkdirAll(typeDir, 0o755); err != nil {
		t.Fatalf("mkdir work type: %v", err)
	}
	manifest := []byte("schema_version: 1\nid: plain\n")
	if err := os.WriteFile(filepath.Join(typeDir, "type.yaml"), manifest, 0o644); err != nil {
		t.Fatalf("write work type manifest: %v", err)
	}

	item, err := store.CreateWorkItem(WorkItemInput{Title: "Plain typed work", Type: "plain"})
	if err != nil {
		t.Fatalf("CreateWorkItem() typed error = %v", err)
	}
	if policy, ok, err := store.GetWorkPolicy(item.ID); err != nil || ok {
		t.Fatalf("expected no policy, got ok=%v policy=%#v err=%v", ok, policy, err)
	}
}

func TestWorkTypePolicyPathCannotEscapeTypeDirectory(t *testing.T) {
	store := newInitializedTestStore(t)
	typeDir := filepath.Join(store.Root(), "types", "bad-policy")
	if err := os.MkdirAll(typeDir, 0o755); err != nil {
		t.Fatalf("mkdir work type: %v", err)
	}
	manifest := []byte("schema_version: 1\nid: bad-policy\npolicy: ../policy.md\n")
	if err := os.WriteFile(filepath.Join(typeDir, "type.yaml"), manifest, 0o644); err != nil {
		t.Fatalf("write work type manifest: %v", err)
	}

	if _, err := store.CreateWorkItem(WorkItemInput{Title: "Bad policy", Type: "bad-policy"}); err == nil {
		t.Fatalf("expected policy path validation error")
	}
}

func TestCreateTypedWorkItemFailsBeforeItemWhenWorkTypeMissing(t *testing.T) {
	store := newInitializedTestStore(t)

	if _, err := store.CreateWorkItem(WorkItemInput{
		Title: "Missing work type",
		Type:  "missing-type",
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown work type, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.Root(), "items", "W-0001.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no item to be created, got %v", err)
	}

	item, err := store.CreateWorkItem(WorkItemInput{Title: "Plain work"})
	if err != nil {
		t.Fatalf("CreateWorkItem() plain error = %v", err)
	}
	if item.ID != "W-0001" {
		t.Fatalf("expected failed work type lookup not to consume id, got %s", item.ID)
	}
}

func TestCreateTypedWorkItemDoesNotExposeItemWhenScaffoldFails(t *testing.T) {
	store := newInitializedTestStore(t)
	typeDir := filepath.Join(store.Root(), "types", "broken-research")
	if err := os.MkdirAll(typeDir, 0o755); err != nil {
		t.Fatalf("mkdir work type: %v", err)
	}
	manifest := []byte("schema_version: 1\nid: broken-research\nscaffold: missing-scaffold\n")
	if err := os.WriteFile(filepath.Join(typeDir, "type.yaml"), manifest, 0o644); err != nil {
		t.Fatalf("write work type manifest: %v", err)
	}

	if _, err := store.CreateWorkItem(WorkItemInput{
		Title: "Broken scaffold",
		Type:  "broken-research",
	}); err == nil {
		t.Fatalf("expected scaffold failure")
	}
	if _, err := os.Stat(filepath.Join(store.Root(), "items", "W-0001.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected failed scaffold not to expose item, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.Root(), "spaces", "W-0001")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected failed scaffold not to publish workspace, got %v", err)
	}
}

func TestAcceptInboxItemWithTypeCreatesScaffold(t *testing.T) {
	store := newInitializedTestStore(t)
	inbox, err := store.AddInboxItem(InboxItemInput{Title: "Research request"})
	if err != nil {
		t.Fatalf("AddInboxItem() error = %v", err)
	}

	item, err := store.AcceptInboxItem(inbox.ID, AcceptInboxOptions{Type: "research"})
	if err != nil {
		t.Fatalf("AcceptInboxItem() typed error = %v", err)
	}
	if item.Type != "research" {
		t.Fatalf("expected typed accepted item, got %#v", item)
	}
	if _, err := os.Stat(filepath.Join(store.Root(), "spaces", item.ID, "RULES.md")); err != nil {
		t.Fatalf("expected accepted typed item workspace: %v", err)
	}
}

func TestListViewUsesSavedFilters(t *testing.T) {
	store := newInitializedTestStore(t)
	if _, err := store.CreateWorkItem(WorkItemInput{Title: "Ready item"}); err != nil {
		t.Fatalf("CreateWorkItem(ready) error = %v", err)
	}
	if _, err := store.CreateWorkItem(WorkItemInput{Title: "Done item", Status: WorkStatusDone}); err != nil {
		t.Fatalf("CreateWorkItem(done) error = %v", err)
	}
	if _, err := store.CreateWorkItem(WorkItemInput{Title: "Blocked item", Status: WorkStatusBlocked}); err != nil {
		t.Fatalf("CreateWorkItem(blocked) error = %v", err)
	}

	ready, err := store.ListView("ready")
	if err != nil {
		t.Fatalf("ListView(ready) error = %v", err)
	}
	if ready.View.ID != "ready" || len(ready.Items) != 1 || ready.Items[0].Title != "Ready item" {
		t.Fatalf("unexpected ready view result: %#v", ready)
	}

	done, err := store.ListView("Done")
	if err != nil {
		t.Fatalf("ListView(Done) error = %v", err)
	}
	if done.View.ID != "done" || len(done.Items) != 1 || done.Items[0].Title != "Done item" {
		t.Fatalf("unexpected done view result: %#v", done)
	}

	blocked, err := store.ListView("blocked")
	if err != nil {
		t.Fatalf("ListView(blocked) error = %v", err)
	}
	if blocked.View.ID != "blocked" || len(blocked.Items) != 1 || blocked.Items[0].Title != "Blocked item" {
		t.Fatalf("unexpected blocked view result: %#v", blocked)
	}

	if _, err := store.ListView("needs-evidence"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected needs-evidence to be absent until evidence rules exist, got %v", err)
	}
}

func TestConcurrentCreateWorkItemsAllocateUniqueIDs(t *testing.T) {
	store := newInitializedTestStore(t)

	const count = 12
	var wg sync.WaitGroup
	errs := make(chan error, count)
	ids := make(chan string, count)
	for range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			item, err := store.CreateWorkItem(WorkItemInput{Title: "Concurrent work"})
			if err != nil {
				errs <- err
				return
			}
			ids <- item.ID
		}()
	}
	wg.Wait()
	close(errs)
	close(ids)

	for err := range errs {
		t.Fatalf("CreateWorkItem() concurrent error = %v", err)
	}
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatalf("duplicate id allocated: %s", id)
		}
		seen[id] = true
		item, err := store.GetWorkItem(id)
		if err != nil {
			t.Fatalf("GetWorkItem(%s) error = %v", id, err)
		}
		if item.ID != id {
			t.Fatalf("expected item %s, got %#v", id, item)
		}
	}
	if len(seen) != count {
		t.Fatalf("expected %d ids, got %d", count, len(seen))
	}
	if _, err := os.Stat(filepath.Join(store.Root(), ".lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected mutation lock to be released, got %v", err)
	}
}

func TestAcceptInboxItemRepairsOpenInboxWhenWorkAlreadyExists(t *testing.T) {
	store := newInitializedTestStore(t)
	inbox, err := store.AddInboxItem(InboxItemInput{Title: "Captured twice"})
	if err != nil {
		t.Fatalf("AddInboxItem() error = %v", err)
	}
	existing, err := store.CreateWorkItem(WorkItemInput{
		Title:         "Recovered work",
		SourceInboxID: inbox.ID,
	})
	if err != nil {
		t.Fatalf("CreateWorkItem() error = %v", err)
	}

	accepted, err := store.AcceptInboxItem(inbox.ID, AcceptInboxOptions{})
	if err != nil {
		t.Fatalf("AcceptInboxItem() repair error = %v", err)
	}
	if accepted.ID != existing.ID {
		t.Fatalf("expected repair to return existing %s, got %s", existing.ID, accepted.ID)
	}
	open, err := store.ListInbox()
	if err != nil {
		t.Fatalf("ListInbox() error = %v", err)
	}
	if len(open) != 0 {
		t.Fatalf("expected repaired inbox to be hidden, got %#v", open)
	}
	items, err := store.ListWorkItems(WorkItemFilter{})
	if err != nil {
		t.Fatalf("ListWorkItems() error = %v", err)
	}
	if len(items) != 1 || items[0].ID != existing.ID {
		t.Fatalf("expected no duplicate work items, got %#v", items)
	}
}

func newInitializedTestStore(t *testing.T) *Store {
	t.Helper()
	store := newTestStore(t)
	if err := store.Init(); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	return store
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	store := New(filepath.Join(t.TempDir(), ".work"))
	base := time.Date(2026, 4, 29, 12, 0, 0, 0, time.UTC)
	tick := 0
	var mu sync.Mutex
	store.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		tick++
		return base.Add(time.Duration(tick) * time.Second)
	}
	return store
}

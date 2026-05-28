package workcli

import (
	"context"

	"github.com/gh-xj/work-cli/internal/work"
)

type workStore interface {
	Init(context.Context) error
	AddInboxItem(context.Context, work.InboxItemInput) (work.InboxItem, error)
	ListInbox(context.Context) ([]work.InboxItem, error)
	GetInboxItem(context.Context, string) (work.InboxItem, error)
	AcceptInboxItem(context.Context, acceptInboxItemInput) (work.AcceptInboxItemResult, error)
	CreateWorkItem(context.Context, work.WorkItemInput) (work.CreateWorkItemResult, error)
	ClaimWorkItem(context.Context, work.ClaimWorkItemInput) (work.ClaimWorkItemResult, error)
	DoneWorkItem(context.Context, work.DoneWorkItemInput) (work.DoneWorkItemResult, error)
	Migrate(context.Context, work.MigrateInput) (work.MigrationResult, error)
	ListView(context.Context, string) (work.ViewResult, error)
	GetWorkItem(context.Context, string) (work.WorkItem, error)
	GetWorkLease(context.Context, string) (work.WorkLease, bool, error)
	GetWorkPolicy(context.Context, string) (work.WorkPolicy, bool, error)
}

type acceptInboxItemInput struct {
	ID      string
	Options work.AcceptInboxOptions
}

type domainStore struct {
	store *work.Store
}

var openWorkStore = func(path string) (workStore, error) {
	return domainStore{store: work.New(path)}, nil
}

func (c *CLI) workStore() (workStore, error) {
	return openWorkStore(c.Store)
}

func (s domainStore) Init(context.Context) error {
	return s.store.Init()
}

func (s domainStore) AddInboxItem(_ context.Context, input work.InboxItemInput) (work.InboxItem, error) {
	return s.store.AddInboxItem(input)
}

func (s domainStore) ListInbox(context.Context) ([]work.InboxItem, error) {
	return s.store.ListInbox()
}

func (s domainStore) GetInboxItem(_ context.Context, id string) (work.InboxItem, error) {
	return s.store.GetInboxItem(id)
}

func (s domainStore) AcceptInboxItem(_ context.Context, input acceptInboxItemInput) (work.AcceptInboxItemResult, error) {
	return s.store.AcceptInboxItemDetailed(input.ID, input.Options)
}

func (s domainStore) CreateWorkItem(_ context.Context, input work.WorkItemInput) (work.CreateWorkItemResult, error) {
	return s.store.CreateWorkItemDetailed(input)
}

func (s domainStore) ClaimWorkItem(_ context.Context, input work.ClaimWorkItemInput) (work.ClaimWorkItemResult, error) {
	return s.store.ClaimWorkItemDetailed(input)
}

func (s domainStore) DoneWorkItem(_ context.Context, input work.DoneWorkItemInput) (work.DoneWorkItemResult, error) {
	return s.store.DoneWorkItem(input)
}

func (s domainStore) Migrate(_ context.Context, input work.MigrateInput) (work.MigrationResult, error) {
	return s.store.Migrate(input)
}

func (s domainStore) ListView(_ context.Context, name string) (work.ViewResult, error) {
	return s.store.ListView(name)
}

func (s domainStore) GetWorkItem(_ context.Context, id string) (work.WorkItem, error) {
	return s.store.GetWorkItem(id)
}

func (s domainStore) GetWorkLease(_ context.Context, id string) (work.WorkLease, bool, error) {
	return s.store.GetWorkLease(id)
}

func (s domainStore) GetWorkPolicy(_ context.Context, id string) (work.WorkPolicy, bool, error) {
	return s.store.GetWorkPolicy(id)
}

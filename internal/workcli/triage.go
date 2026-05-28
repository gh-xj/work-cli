package workcli

import (
	"context"
	"fmt"

	"github.com/gh-xj/work-cli/internal/work"
)

type TriageCmd struct {
	Accept TriageAcceptCmd `cmd:"" help:"accept an inbox item"`
}

type TriageAcceptCmd struct {
	ID          string   `arg:"" help:"inbox item id"`
	Title       string   `help:"work item title override"`
	Type        string   `help:"work type id"`
	Description string   `help:"work item description override"`
	Status      string   `help:"initial work status" enum:"ready,active,blocked,done,cancelled" default:"ready"`
	Priority    string   `help:"priority label"`
	Area        string   `help:"work area"`
	Labels      []string `name:"label" help:"label to attach; repeatable"`
}

func (c *TriageAcceptCmd) Run(globals *CLI) error {
	store, err := globals.workStore()
	if err != nil {
		return err
	}
	result, err := store.AcceptInboxItem(context.Background(), acceptInboxItemInput{
		ID: c.ID,
		Options: work.AcceptInboxOptions{
			Title:       c.Title,
			Type:        c.Type,
			Description: c.Description,
			Status:      work.WorkStatus(c.Status),
			Priority:    c.Priority,
			Area:        c.Area,
			Labels:      c.Labels,
		},
	})
	if err != nil {
		return err
	}
	item := result.Item
	out := globals.stdout()
	if globals.JSON {
		payload := map[string]any{
			"store":   globals.Store,
			"item":    item,
			"attempt": result.Attempt,
		}
		if workspace := workspacePayload(globals.Store, item); workspace != nil {
			payload["workspace"] = workspace
		}
		return emitJSON(out, payload)
	}
	if id := fieldString(item, "ID", "Id"); id != "" {
		_, err = fmt.Fprintf(out, "accepted %s (%s)\n", id, result.Attempt.Path)
		return err
	}
	return printRecord(out, item)
}

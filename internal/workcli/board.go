package workcli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gh-xj/work-cli/internal/work"
)

type BoardCmd struct {
	Out string `short:"o" help:"write the HTML here (default: board.out in config.yaml, relative to the store, else board.html); - for stdout"`
}

func boardPath(st *work.Store, cfg work.Config) string {
	out := cfg.Board.Out
	if out == "" {
		out = "board.html"
	}
	if filepath.IsAbs(out) {
		return out
	}
	return filepath.Join(st.Root(), out)
}

// refreshBoard re-renders the board after a write when board.auto is set.
// A failure is reported but does not fail the write that already happened.
func (g *CLI) refreshBoard() { g.refreshBoardOf(g.store()) }

// refreshBoardOf is refreshBoard for the store a command wrote to, which is
// not this one when the id said name:W-NNNN.
func (g *CLI) refreshBoardOf(st *work.Store) {
	cfg, err := st.Config()
	if err != nil || !cfg.Board.Auto {
		return
	}
	err = cfg.StageError()
	var items []*work.Item
	if err == nil {
		items, _, err = st.Items()
	}
	if err == nil {
		err = os.WriteFile(boardPath(st, cfg), work.RenderBoard(cfg, items, st.Now()), 0o644)
	}
	if err != nil {
		fmt.Fprintf(g.stderr(), "work: board not refreshed: %v\n", err)
	}
}

func (c *BoardCmd) Run(g *CLI) error {
	st := g.store()
	cfg, err := st.Config()
	if err != nil {
		return err
	}
	if err := cfg.StageError(); err != nil {
		return err
	}
	items, bad, err := st.Items()
	if err != nil {
		return err
	}
	html := work.RenderBoard(cfg, items, st.Now())
	out := c.Out
	if out == "" {
		out = boardPath(st, cfg)
	}
	if out == "-" {
		_, err = g.stdout().Write(html)
		return err
	}
	if err := os.WriteFile(out, html, 0o644); err != nil {
		return err
	}
	if g.JSON {
		if err := g.emit(map[string]any{"store": g.Store, "board": out, "items": len(items)}); err != nil {
			return err
		}
		return g.reportBad(bad)
	}
	fmt.Fprintln(g.stdout(), out)
	return g.reportBad(bad)
}

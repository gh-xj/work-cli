package workcli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gh-xj/work-cli/internal/work"
)

type BoardCmd struct {
	Out string `short:"o" help:"write the HTML here (default: board.out in config.yaml, else <store>/board.html); - for stdout"`
}

func (c *BoardCmd) Run(g *CLI) error {
	st := g.store()
	cfg, err := st.Config()
	if err != nil {
		return err
	}
	items, bad, err := st.Items()
	if err != nil {
		return err
	}
	html := work.RenderBoard(cfg, items, st.Now())
	out := c.Out
	if out == "" {
		out = cfg.Board.Out
	}
	if out == "" {
		out = filepath.Join(st.Root(), "board.html")
	}
	if out == "-" {
		_, err = g.stdout().Write(html)
		return err
	}
	if err := os.WriteFile(out, html, 0o644); err != nil {
		return err
	}
	if g.JSON {
		return g.emit(map[string]any{"store": g.Store, "board": out, "items": len(items)})
	}
	fmt.Fprintln(g.stdout(), out)
	return g.reportBad(bad)
}

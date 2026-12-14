package work

import "time"

// RenderBoard renders the store as one static HTML page.
func RenderBoard(cfg Config, items []*Item, now time.Time) []byte {
	return []byte("<!doctype html>\n")
}

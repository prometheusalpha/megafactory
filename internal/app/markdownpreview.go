package app

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

type markdownMode int

const (
	markdownDefault markdownMode = iota
	markdownSource
	markdownSplit
	markdownRendered
)

type markdownPreview struct {
	mode     markdownMode
	buffer   *editor.Buffer
	snapshot editor.Snapshot
	text     string
	scroll   markdownScroll
}

func isMarkdownFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

func (a *App) markdownMode(c *ui.Context, t *tab) markdownMode {
	if t.markdown.mode != markdownDefault {
		return t.markdown.mode
	}
	width, _ := c.Size()
	width -= 2 * gap
	if a.showSidebar {
		width -= a.sidebarW + gap
	}
	if width < 640 {
		return markdownRendered
	}
	return markdownSplit
}

func markdownControls(c *ui.Context, k *colors, p *markdownPreview, mode markdownMode) {
	ui.Row(c).Padding(0, 8, 0, 0).Shrink(0).AlignItems(ui.Center).Children(func() {
		track(k, ui.Row(c)).Children(func() {
			for i, label := range []string{"Source", "Split", "Preview"} {
				choice := markdownSource + markdownMode(i)
				c.Key(label)
				trackTab(k, ui.ButtonBase(c), mode == choice).PaddingX(8).Label(label).
					AccessSelected(mode == choice).OnClick(func() { p.mode = choice }).Children(func() {
					ui.Text(c, label).FontSize(12).TextColor(k.text).SingleLine()
				})
			}
		})
	})
}

func (a *App) markdownEditor(c *ui.Context, k *colors, t *tab) {
	mode := a.markdownMode(c, t)
	ui.Row(c.Key("markdown:" + t.path)).FillWidth().Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		if mode != markdownRendered {
			ui.Column(c.Key("source")).Basis(0).Grow(1).MinWidth(0).MinHeight(0).Clip().Children(func() {
				a.sourceEditor(c, k, t)
			})
		}
		if mode == markdownSplit {
			ui.Box(c).Width(1).Shrink(0).Background(k.panelBorder)
		}
		if mode != markdownSource {
			p := &t.markdown
			buf := t.ed.Buffer
			changed := p.buffer != buf || p.snapshot.Version() != buf.Version()
			if changed {
				p.buffer, p.snapshot = buf, buf.Snapshot()
				p.text = p.snapshot.String()
			}
			if changed || mode != markdownSplit {
				p.scroll.synced = false
				p.scroll.retriedLayout = false
			}
			ui.Scroll(c.Key("preview")).TrackScroll(&p.scroll.preview).Basis(0).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
				content := ui.Column(c).FillWidth().Padding(20, 24).AlignItems(ui.Center)
				bounds := content.LayoutBounds()
				options := markdown.Options{Theme: &markdown.Theme{
					Text: k.text, Muted: k.textMuted, CodeFont: code.family(), CodeColors: t.ed.Theme,
				}}
				if mode == markdownSplit {
					options.Block = p.scroll.markBlocks(t.ed, p.snapshot, bounds.Y)
				}
				content.Children(func() {
					markdown.View(c, p.text, &options).FillWidth().MaxWidth(720)
				})
				if mode == markdownSplit {
					p.scroll.sync(c, t.ed, bounds, p.snapshot.LineCount())
				}
			})
		} else {
			t.markdown.scroll.synced = false
			t.markdown.scroll.retriedLayout = false
		}
	})
}

package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func renderCompletions(c *ui.Context, panel ui.Element, menu *editor.CompletionMenu) {
	t, code := c.Theme(), menu.Theme()
	font, lineHeight := menu.Font(), menu.LineHeight()
	panel.Background(t.Surface).Border(1, t.Border).Radius(t.Radius).Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, 0.2)).
		Padding(t.Space(1)).MaxHeight(lineHeight*9 + t.Space(2)).MinWidth(t.Space(60)).MaxWidth(t.Space(150))
	items := menu.Items()
	panel.Children(func() {
		ui.Scroll(c.Key("rows")).MaxHeight(lineHeight * 9).Children(func() {
			for i, item := range items[:min(len(items), 200)] {
				row := menu.Item(i).Row().Justify(ui.Start).Gap(t.Space(2)).AlignItems(ui.Center).Padding(t.Space(0.5), t.Space(1.5)).
					Radius(t.Radius - 2).Height(lineHeight + 2)
				if i == menu.Selected() {
					row.Background(t.Accent.Alpha(0.18))
				}
				row.Children(func() {
					// Keep a two-character kind, such as {}, on the same baseline.
					ui.Text(c, item.Kind.Icon()).Font("monospace").FontSize(12).TextColor(code.TokenColor(item.Kind.Token())).
						Width(24).Shrink(0).TextAlign(ui.Center).SingleLine().NoWrap()
					ui.Text(c, item.Label).Font(font.Family).FontSize(font.Size).TextColor(code.Text).SingleLine().Shrink(1)
					if item.Detail != "" {
						ui.Text(c, item.Detail).FontSize(font.Size - 1).TextColor(t.TextMuted).SingleLine().Shrink(1).Grow(1).TextAlign(ui.End)
					}
				})
			}
		})
		if index := menu.Selected(); index < len(items) && items[index].Documentation != "" {
			ui.Box(c).Height(1).Background(t.Border).Margin(t.Space(1), 0)
			ui.Text(c, items[index].Documentation).FontSize(t.FontSize-1).TextColor(t.TextMuted).MaxWidth(t.Space(140)).Padding(t.Space(0.5), t.Space(1.5))
		}
	})
}

package history

import "github.com/egoist/mygo/ui"

var graphColors = [...]ui.Color{
	ui.Hex("#528bde"), ui.Hex("#b36bc9"), ui.Hex("#429e73"),
	ui.Hex("#cd8b3d"), ui.Hex("#d06380"), ui.Hex("#3199ac"),
}

const RowHeight = 25

func Cell(c *ui.Context, row Row, width int, selected bool) {
	const laneWidth = 12
	ui.Box(c).Width(float32(width * laneWidth)).Height(RowHeight).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		step := r.W / float32(width)
		x := func(lane int) float32 { return r.X + (float32(lane)+0.5)*step }
		mid := r.Y + r.H/2
		for _, e := range row.Edges {
			color := graphColors[e.Color%len(graphColors)]
			if e.Incoming {
				p.Line(x(e.From), r.Y, x(e.To), mid, 1.5, color)
			} else {
				from, to := x(e.From), x(e.To)
				bottom := r.Y + r.H
				if e.From == e.To {
					p.Line(from, mid, to, bottom, 1.5, color)
				} else {
					bend := (bottom - mid) * 0.65
					var curve ui.Path
					curve.MoveTo(from, mid).CubeTo(from, mid+bend, to, bottom-bend, to, bottom)
					p.StrokePath(&curve, 1.5, color)
				}
			}
		}
		center := x(row.Lane)
		if selected {
			p.Fill(ui.Rect{X: center - 5, Y: mid - 5, W: 10, H: 10}, p.Theme().AccentText, 5)
		}
		p.Fill(ui.Rect{X: center - 3.5, Y: mid - 3.5, W: 7, H: 7}, graphColors[row.Color%len(graphColors)], 3.5)
	})
}

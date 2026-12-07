package app

import (
	"cmp"
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

type markdownScrollPoint struct {
	source, preview float64
}

type markdownScroll struct {
	preview ui.ScrollState
	points  []markdownScrollPoint
	last    markdownScrollPoint

	waiting       bool
	retriedLayout bool
	synced        bool
	previewDrives bool
}

func (s *markdownScroll) markBlocks(ed *editor.State, snap editor.Snapshot, top float32) func(*ui.Context, *parser.Document, int) bool {
	s.points = append(s.points[:0], markdownScrollPoint{})
	s.waiting = false
	return func(c *ui.Context, doc *parser.Document, i int) bool {
		b := doc.Block(i)
		if b.Kind == parser.Frontmatter {
			return false
		}
		// MyGo builds the default block below the marker. A new snapshot
		// gets new markers so it cannot pick up the old block positions.
		key := struct {
			buffer  *editor.Buffer
			version uint64
		}{ed.Buffer, snap.Version()}
		r := ui.Box(c.Key(key)).Width(1).Height(0).LayoutBounds()
		if r.W == 0 {
			s.waiting = true
			return false
		}
		point := markdownScrollPoint{
			source:  ed.LineTop(snap.Pos(b.Start).Line),
			preview: float64(r.Y - top),
		}
		last := s.points[len(s.points)-1]
		// Nested blocks may start at the same position. Footnotes can
		// render after blocks that follow them in the source.
		if point.source > last.source && point.preview > last.preview {
			s.points = append(s.points, point)
		}
		return false
	}
}

func (s *markdownScroll) sync(c *ui.Context, ed *editor.State, content ui.Rect, lines int) {
	if s.waiting || content.H <= 0 || ed.ViewportHeight() <= 0 {
		if !s.retriedLayout {
			s.retriedLayout = true
			c.AnimationFrame()
		}
		return
	}
	s.retriedLayout = false
	const tolerance = 0.25
	current := markdownScrollPoint{ed.ScrollY(), float64(s.preview.Y)}
	switch {
	case !s.synced || math.Abs(current.source-s.last.source) > tolerance:
		s.previewDrives = false
	case math.Abs(current.preview-min(s.last.preview, float64(s.preview.MaxY))) > tolerance:
		s.previewDrives = true
	}
	s.synced = true

	end := markdownScrollPoint{ed.LineTop(lines), float64(content.H)}
	last := s.points[len(s.points)-1]
	if end.source > last.source && end.preview > last.preview {
		s.points = append(s.points, end)
	}
	if s.previewDrives {
		y := markdownScrollOffset(s.points, current.preview, true)
		if math.Abs(y-current.source) > tolerance {
			ed.SetScrollY(y)
			current.source = ed.ScrollY()
		}
	} else {
		y := min(float32(markdownScrollOffset(s.points, current.source, false)), s.preview.MaxY)
		if math.Abs(float64(y)-current.preview) > tolerance {
			s.preview.Y = y
			current.preview = float64(y)
		}
	}
	s.last = current
}

func markdownScrollOffset(points []markdownScrollPoint, y float64, fromPreview bool) float64 {
	axes := func(point markdownScrollPoint) (float64, float64) {
		if fromPreview {
			return point.preview, point.source
		}
		return point.source, point.preview
	}
	i, _ := slices.BinarySearchFunc(points, y, func(point markdownScrollPoint, y float64) int {
		from, _ := axes(point)
		return cmp.Compare(from, y)
	})
	if i == 0 || i == len(points) {
		_, to := axes(points[min(i, len(points)-1)])
		return to
	}
	fromStart, toStart := axes(points[i-1])
	fromEnd, toEnd := axes(points[i])
	fraction := (y - fromStart) / (fromEnd - fromStart)
	return toStart + fraction*(toEnd-toStart)
}

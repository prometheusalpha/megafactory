package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// fieldH is the height of a dialog's one-line field.
const fieldH = 28

// dialogLook is the colors of a dialog in the theme of the settings, which
// the window's own colors take only a background from.
type dialogLook struct {
	colors
	sidebar, field, fieldBorder ui.Color
	accent, onAccent            ui.Color
	success, danger             ui.Color
	// theme is for the widgets inside: the caret, the selection and the
	// placeholders take their colors from it.
	theme *ui.Theme
}

func dialogLookOf(c *ui.Context, k *colors) *dialogLook {
	th := *c.Theme()
	d := &dialogLook{colors: *k, accent: th.Accent, onAccent: th.AccentText, success: th.Success, danger: th.Danger}
	if t, _, _ := themes.pick(th.Dark); t != nil {
		bg, fg := t.Background, t.Foreground
		d.dialog = bg
		d.panel = bg.Mix(fg, 0.05)
		d.panelBorder = fg.Alpha(0.14)
		d.text, d.textMuted, d.textFaint = fg, fg.Mix(bg, 0.25), fg.Mix(bg, 0.4)
		d.iconMuted = d.textMuted
		d.hover, d.pressed = fg.Alpha(0.08), fg.Alpha(0.14)
		d.accent, d.success, d.danger = t.Palette[ansiBlue], t.Palette[ansiGreen], t.Palette[ansiRed]
		d.selected = d.accent.Alpha(0.18)
		d.onAccent = ui.RGB(255, 255, 255)
		if !isDark(d.accent) {
			d.onAccent = ui.RGB(17, 17, 27)
		}
		th.Dark = isDark(bg)
	}
	d.sidebar = d.dialog.Mix(ui.RGB(0, 0, 0), 0.035)
	d.field = d.dialog.Mix(d.text, 0.06)
	d.fieldBorder = d.text.Alpha(0.12)
	if th.Dark {
		d.sidebar = d.dialog.Mix(ui.RGB(0, 0, 0), 0.14)
	}
	th.Background, th.Text, th.TextMuted = d.dialog, d.text, d.textFaint
	th.Accent, th.AccentText, th.Focus = d.accent, d.onAccent, d.accent
	th.Selection = d.accent.Alpha(0.3)
	th.Scrollbar = d.text.Alpha(0.25)
	d.theme = &th
	return d
}

// fieldLook gives a field the chrome a dialog needs: the Base widgets come
// without any, which would leave a dialog's fields invisible on its face.
func fieldLook(d *dialogLook, e ui.Element) ui.Element {
	border := d.fieldBorder
	if e.FocusWithin() {
		border = d.accent
	}
	return e.Background(d.field).Border(1, border).Radius(7).FocusRing(false)
}

// primaryButton is the one button of a dialog that does what it is for.
func primaryButton(c *ui.Context, d *dialogLook, label string, enabled bool) ui.Element {
	b := ui.Row(c).Height(fieldH).Padding(0, 14).AlignItems(ui.Center).Radius(8).Shrink(0).
		Role(ui.RoleButton).Label(label).Disabled(!enabled)
	bg := d.accent
	switch {
	case !enabled:
	case b.Pressed():
		bg = bg.Mix(d.text, 0.2)
	case b.Hovered():
		bg = bg.Mix(d.text, 0.1)
	}
	b.Background(bg)
	if enabled {
		b.Cursor(ui.CursorPointer)
	} else {
		b.Opacity(0.4)
	}
	b.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
	b.Children(func() { ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(d.onAccent) })
	return b
}

// secondaryButton is a button next to the primary one.
func secondaryButton(c *ui.Context, d *dialogLook, label string, enabled bool) ui.Element {
	b := textButton(c, &d.colors, label).Height(fieldH).Padding(0, 14).Radius(8).Shrink(0).
		Border(1, d.fieldBorder).Disabled(!enabled)
	if !enabled {
		b.Background(ui.Transparent).Opacity(0.4)
	}
	return b
}

// toastsView shows c.Toast's messages in the theme's colors: the toolkit's
// own take its palette. It is built last, over the dialogs.
func toastsView(c *ui.Context, k *colors) {
	d := dialogLookOf(c, k)
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Padding(0, 16, 40, 16).Gap(8).AlignItems(ui.Center)
		for _, t := range toasts {
			toast := ui.ToastBase(c, t)
			toast.Root.Row().Height(36).MaxWidth(420).Padding(0, 14, 0, 12).Gap(8).AlignItems(ui.Center).Radius(10).
				Background(d.field).Border(1, d.panelBorder).Shadow(0, 8, 24, 0, k.shadowFocused).
				Transition(ui.ElementTransition{Enter: &ui.Motion{Y: 8}, Exit: &ui.Motion{}})
			toast.Root.Children(func() {
				ui.Icon(c, icon("circle-check")).Size(15, 15).TextColor(d.success).Shrink(0)
				ui.Text(c, t.Title).FontSize(12.5).TextColor(d.text).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
			})
		}
	})
}

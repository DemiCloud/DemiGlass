package ui

import "strings"

// bodyW is the logical width of the text in the ready-made dialogs.
const bodyW = 360

const dialogTextSize = 13

// AboutInfo is what an About dialog shows. Every field is optional.
type AboutInfo struct {
	Name        string
	Version     string
	Description string
	URL         string // shown as a link that opens in the browser
}

// maxBodyLines is how many lines of text a dialog shows before the text
// scrolls: an Alert longer than this gets a read-only, copyable view.
const maxBodyLines = 12

// Alert shows title and text in a modal with one OK button. Text longer than
// a dozen lines scrolls and can be selected and copied. Call it from the
// loop (an event, a click or a Post func).
func (a *App) Alert(title, text string) {
	var b View
	var sz Size
	if lines := a.bodyLines(text); len(lines) > maxBodyLines {
		sb := a.newScrollBody(lines)
		b, sz = sb, sb.size()
	} else {
		tb := &textBody{a: a, lines: lines}
		b, sz = tb, tb.size()
	}
	d := &Dialog{Title: title, Body: b, BodySize: sz}
	d.Right = []DialogButton{{Label: lang.OK, Default: true, Cancel: true}}
	d.Open(a)
}

// Confirm shows title and text in a modal with a confirm button and Cancel.
// okLabel names the confirm button ("" is Strings.OK, so "Delete" or "Save"
// can say what it does). ok runs when the user chooses it; Cancel and Esc
// just close the dialog. Enter presses the confirm button.
func (a *App) Confirm(title, text, okLabel string, ok func()) {
	a.confirm(title, text, okLabel, false, ok)
}

// ConfirmDanger is Confirm for a destructive action: the confirm button is
// drawn in the danger colour and Enter presses Cancel, so a stray key cannot
// confirm.
func (a *App) ConfirmDanger(title, text, okLabel string, ok func()) {
	a.confirm(title, text, okLabel, true, ok)
}

func (a *App) confirm(title, text, okLabel string, danger bool, ok func()) {
	if okLabel == "" {
		okLabel = lang.OK
	}
	b := &textBody{a: a, lines: a.bodyLines(text)}
	d := &Dialog{Title: title, Body: b, BodySize: b.size()}
	d.Right = []DialogButton{
		{Label: okLabel, Do: ok, Default: !danger, Danger: danger},
		{Label: lang.Cancel, Cancel: true, Default: danger},
	}
	d.Open(a)
}

// About shows the application's name, version, description and link in a
// modal with one Close button. The title is "About" and the name.
func (a *App) About(info AboutInfo) {
	b := &aboutBody{a: a, info: info, lines: a.bodyLines(info.Description)}
	if info.URL != "" {
		b.link = &Link{Text: info.URL, OnClick: func() { Open(info.URL) }}
	}
	title := lang.About
	if info.Name != "" {
		title += " " + info.Name
	}
	d := &Dialog{Title: title, Body: b, BodySize: b.size()}
	d.Right = []DialogButton{{Label: lang.Close, Default: true, Cancel: true}}
	d.Open(a)
}

// bodyLines wraps s to the dialog's text width.
func (a *App) bodyLines(s string) []string {
	if s == "" {
		return nil
	}
	return a.wrap(s, a.either(bodyW, 45*cellW), dialogTextSize)
}

// pitch is the distance between two lines of dialog text, in pixels.
func (a *App) pitch() int32 {
	p := a.lineHeight(dialogTextSize, false)
	if !a.rd.cell {
		p += p / 4
	}
	return p
}

// logical converts device pixels to the logical pixels BodySize is in.
func (a *App) logical(px int32) int32 {
	const ref = 100
	s := float64(a.px(ref)) / ref
	if s <= 0 {
		s = 1
	}
	return max(int32(float64(px)/s+0.999), 1)
}

// textBody is a paragraph.
type textBody struct {
	a     *App
	lines []string
}

func (b *textBody) size() Size {
	return Size{W: bodyW, H: b.a.logical(int32(len(b.lines)) * b.a.pitch())}
}

func (b *textBody) Draw(c *Canvas, r Rect) {
	y := r.Y
	for i, l := range b.lines {
		c.SelectableText("dialog", i, l, r.X, y, dialogTextSize, false, c.a.theme.Text)
		y += c.a.pitch()
	}
}

func (b *textBody) Event(Event) bool { return false }

// scrollBody is long dialog text in a read-only TextArea: it scrolls and its
// text can be selected and copied.
type scrollBody struct {
	a *App
	t *TextArea
}

func (a *App) newScrollBody(lines []string) *scrollBody {
	t := NewTextArea(strings.Join(lines, "\n"))
	t.ReadOnly, t.NoLineNumbers = true, true
	return &scrollBody{a: a, t: t}
}

func (b *scrollBody) size() Size {
	return Size{W: bodyW, H: b.a.logical(int32(maxBodyLines) * b.a.pitch())}
}

func (b *scrollBody) Draw(c *Canvas, r Rect) {
	if c.a.focusArea == nil && c.a.focus == nil {
		c.Focus(b.t)
	}
	c.TextArea(b.t, r, c.Focused(b.t))
}

func (b *scrollBody) Event(Event) bool { return false }

// aboutBody is the version, the description and a link.
type aboutBody struct {
	a     *App
	info  AboutInfo
	lines []string
	link  *Link
}

func (b *aboutBody) rows() (n int32) {
	n = int32(len(b.lines))
	if b.info.Version != "" {
		n++
	}
	return n
}

func (b *aboutBody) size() Size {
	a := b.a
	h := b.rows() * a.pitch()
	if b.link != nil {
		h += a.uy(a.metrics().ControlH)
	}
	return Size{W: bodyW, H: a.logical(h)}
}

func (b *aboutBody) Draw(c *Canvas, r Rect) {
	a, y := c.a, r.Y
	if b.info.Version != "" {
		c.Text(b.info.Version, r.X, y, dialogTextSize, true, a.theme.Text)
		y += a.pitch()
	}
	for _, l := range b.lines {
		c.Text(l, r.X, y, dialogTextSize, false, a.theme.Text)
		y += a.pitch()
	}
	if b.link != nil {
		b.link.Draw(c, r.X, y)
	}
}

func (b *aboutBody) Event(e Event) bool { return b.link != nil && b.link.Event(e) }

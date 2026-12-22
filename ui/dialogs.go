package ui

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

// Alert shows title and text in a modal with one OK button. Call it from the
// loop (an event, a click or a Post func).
func (a *App) Alert(title, text string) {
	b := &textBody{a: a, lines: a.bodyLines(text)}
	d := &Dialog{Title: title, Body: b, BodySize: b.size()}
	d.Right = []DialogButton{{Label: lang.OK, Default: true, Cancel: true}}
	d.Open(a)
}

// Confirm shows title and text in a modal with OK and Cancel buttons. ok runs
// when the user chooses OK; Cancel and Esc just close it. Enter presses OK.
func (a *App) Confirm(title, text string, ok func()) {
	a.confirm(title, text, false, ok)
}

// ConfirmDanger is Confirm for a destructive action: OK is drawn in the
// danger colour and Enter presses Cancel, so a stray key cannot confirm.
func (a *App) ConfirmDanger(title, text string, ok func()) {
	a.confirm(title, text, true, ok)
}

func (a *App) confirm(title, text string, danger bool, ok func()) {
	b := &textBody{a: a, lines: a.bodyLines(text)}
	d := &Dialog{Title: title, Body: b, BodySize: b.size()}
	d.Right = []DialogButton{
		{Label: lang.OK, Do: ok, Default: !danger, Danger: danger},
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
	for _, l := range b.lines {
		c.Text(l, r.X, y, dialogTextSize, false, c.a.theme.Text)
		y += c.a.pitch()
	}
}

func (b *textBody) Event(Event) bool { return false }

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

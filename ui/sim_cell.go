package ui

import "golang.org/x/image/font"

// simCellPainter is a cell painter with nowhere to present to.
type simCellPainter struct{ *cellPainter }

func (simCellPainter) present() {}

// CellSim is Sim on a character grid: the same app as in a terminal (cell
// metrics, cell painter), with no terminal. Pointer positions are cells.
type CellSim struct {
	a *App
	p *cellPainter
}

// NewCellSim makes an app from cfg in a cols x rows grid and draws the first
// frame.
func NewCellSim(cfg Config, cols, rows int) *CellSim {
	a := New(cfg)
	p := newCellPainter()
	p.resize(cols, rows)
	a.pnt, a.w, a.h, a.scale, a.ratio = simCellPainter{p}, int32(cols*cellW), int32(rows*cellH), 1, 1
	a.square, a.cell = true, true
	a.faces = map[faceKey]font.Face{}
	a.texts = map[textKey]*texture{}
	a.icons = map[string]*texture{}
	a.selText = map[string][]string{}
	a.selSeps = map[string][]string{}
	a.rec = true
	if cfg.Root == nil {
		a.AddPage("", nullView{})
	}
	s := &CellSim{a: a, p: p}
	s.Frame()
	return s
}

// App is the app being driven.
func (s *CellSim) App() *App { return s.a }

// Frame runs queued Post calls and draws a frame.
func (s *CellSim) Frame() {
	s.a.drain()
	s.a.seen = s.a.seen[:0]
	s.a.render()
}

func (s *CellSim) send(e Event) { s.a.event(e); s.Frame() }

func cellXY(col, row int) (int32, int32) {
	return int32(col*cellW + cellW/2), int32(row*cellH + cellH/2)
}

// Move puts the pointer in the cell col, row.
func (s *CellSim) Move(col, row int) {
	x, y := cellXY(col, row)
	s.send(Event{Kind: EventMouseMove, X: x, Y: y})
}

// Click presses and releases the left button in the cell col, row.
func (s *CellSim) Click(col, row int) {
	s.Move(col, row)
	x, y := cellXY(col, row)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
}

// Key presses the key with scancode sc.
func (s *CellSim) Key(sc int32) { s.send(Event{Kind: EventKey, Key: sc}) }

// Type enters text as if typed.
func (s *CellSim) Type(text string) { s.send(Event{Kind: EventText, Text: text}) }

// Grid is the screen as text, one line per row, trailing blanks trimmed.
func (s *CellSim) Grid() string { return s.p.dump() }

// Cell is the cell at col, row.
func (s *CellSim) Cell(col, row int) cell { return s.p.cells[row*s.p.cols+col] }

// Find is the cell position of the first text drawn equal to text.
func (s *CellSim) Find(text string) (col, row int, ok bool) {
	for _, t := range s.a.seen {
		if t.Text == text {
			return int(t.Rect.X) / cellW, int(t.Rect.Y) / cellH, true
		}
	}
	return 0, 0, false
}

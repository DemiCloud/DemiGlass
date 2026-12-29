package ui

import "math"

// Metrics are the sizes widgets lay out with. In pixel mode they are logical
// pixels (scaled by App.px); in cell mode (a terminal, Cells true) they are
// whole character cells. A field left at zero takes the mode's default, so a
// theme can set only what it wants to change. A Metrics whose Cells does not
// match the backend is ignored.
type Metrics struct {
	Cells bool // values are cells, not pixels

	ControlH    float64 // button, field, checkbox row, list and tree row
	RowH        float64 // table body row
	HeaderH     float64 // table header
	ToolbarH    float64 // page tab bar
	StatusH     float64 // status bar
	MenuBarH    float64 // menu bar
	Pad         float64 // inner horizontal padding of fields, buttons and rows
	Gap         float64 // space between sibling controls
	PadSmall    float64 // small padding
	ScrollW     float64 // drawn scrollbar width
	ScrollHit   float64 // width of the strip that grabs a scrollbar
	ScrollInset float64 // distance from a box's right edge to its scrollbar's left edge
	ThumbMin    float64 // shortest scrollbar thumb
	CheckSize   float64 // checkbox and radio box
	TabH        float64 // tab strip height
	TabPad      float64 // padding either side of a tab's label
	ArrowW      float64 // room for a sort arrow or drop arrow

	ItemH      float64 // menu and dropdown item
	SepH       float64 // menu separator
	PopupPad   float64 // above the first and below the last item of a popup
	MenuIndent float64 // left edge of a menu item's label, for the check column
	MenuTail   float64 // right margin of a menu item's shortcut
	PopupW     float64 // narrowest popup
	MenuExtra  float64 // room a menu adds to its widest label and shortcut
	BarPad     float64 // before the first menu bar label
	LabelPad   float64 // either side of a menu bar label
	ThumbW     float64 // slider thumb
	ProgressH  float64 // progress bar
	ProgressLH float64 // progress bar with a label
	SwitchW    float64 // switch track
	DropBorder float64 // outline of a highlighted drop zone
	DropDash   float64 // dash length of a large drop zone's border
	DropGap    float64 // room under a control Canvas.OpenPopup adds to the list's top
	ButtonMinW float64 // narrowest button, so "OK" is still easy to hit
	FieldMinW  float64 // narrowest text field, room for a few characters
	FieldPad   float64 // before the text of a combo or date picker
	DropW      float64 // the arrow of a combo or date picker
	SpinW      float64 // the arrows of a spin box
	GlyphW     float64 // an expander's disclosure glyph
	RadioSize  float64 // radio button circle
	TipW       float64 // widest a tooltip grows before its text wraps
	PanelEdge  float64 // the strip along a Panel's edge that resizes it
	TileW      float64 // VirtualGrid cell width, unless CellW is set
	TileH      float64 // VirtualGrid cell height, unless CellH is set
}

// PixelMetrics is the default size set for a window: logical pixels.
func PixelMetrics() Metrics {
	return Metrics{
		ControlH: 32, RowH: 24, HeaderH: 26, ToolbarH: 44, StatusH: 28, MenuBarH: 28,
		Pad: 8, Gap: 6, PadSmall: 4, DropBorder: 2, DropDash: 6, ScrollW: 4, ScrollHit: 12, ScrollInset: 6,
		ThumbMin: 24, CheckSize: 20, TabH: 30, TabPad: 14, ArrowW: 12,
		ItemH: 30, SepH: 9, PopupPad: 4, MenuIndent: 28, MenuTail: 14, PopupW: 200, MenuExtra: 72,
		BarPad: 6, LabelPad: 10, ThumbW: 16, ProgressH: 8, ProgressLH: 20, SwitchW: 36, DropGap: 4,
		ButtonMinW: 72, FieldMinW: 80, FieldPad: 12, DropW: 28, SpinW: 20, GlyphW: 24, RadioSize: 18, TipW: 320, PanelEdge: 5, TileW: 96, TileH: 96,
	}
}

// CompactMetrics is a denser pixel set, for apps that show a lot of rows.
func CompactMetrics() Metrics {
	m := PixelMetrics()
	m.ControlH, m.RowH, m.HeaderH = 26, 20, 22
	m.ToolbarH, m.StatusH, m.MenuBarH = 36, 24, 24
	m.Pad, m.Gap, m.PadSmall = 6, 5, 3
	m.TabH, m.TabPad = 26, 10
	return m
}

// CellMetrics is the default size set for a terminal: whole cells, one row
// per control.
func CellMetrics() Metrics {
	return Metrics{
		Cells:    true,
		ControlH: 1, RowH: 1, HeaderH: 1, ToolbarH: 1, StatusH: 1, MenuBarH: 1,
		Pad: 1, Gap: 1, PadSmall: 0, DropBorder: 1, DropDash: 1, ScrollW: 1, ScrollHit: 1, ScrollInset: 1,
		ThumbMin: 1, CheckSize: 3, TabH: 1, TabPad: 1, ArrowW: 1,
		ItemH: 1, SepH: 1, PopupPad: 0, MenuIndent: 3, MenuTail: 1, PopupW: 20, MenuExtra: 8,
		BarPad: 0, LabelPad: 1, ThumbW: 1, ProgressH: 1, ProgressLH: 1, SwitchW: 4, DropGap: 0,
		ButtonMinW: 8, FieldMinW: 8, FieldPad: 1, DropW: 2, SpinW: 2, GlyphW: 2, RadioSize: 3, TipW: 48, PanelEdge: 1, TileW: 12, TileH: 5,
	}
}

// Compact returns t with the compact pixel metrics. A terminal ignores them.
func (t Theme) Compact() Theme {
	t.Metrics = CompactMetrics()
	return t
}

// metrics is the theme's Metrics with the mode's defaults in the gaps.
func (a *App) metrics() Metrics {
	m := a.baseMetrics()
	if k := a.rd.tscale(); k != 1 { // what holds text grows with it; the rest (gaps, bars, thumbs) does not
		for _, v := range []*float64{&m.ControlH, &m.RowH, &m.HeaderH, &m.ToolbarH, &m.StatusH, &m.MenuBarH,
			&m.TabH, &m.ItemH, &m.ProgressLH, &m.CheckSize, &m.ArrowW, &m.MenuIndent, &m.MenuTail, &m.MenuExtra, &m.PopupW, &m.ButtonMinW, &m.FieldMinW, &m.TileW, &m.TileH} {
			*v *= k
		}
	}
	return m
}

func (a *App) baseMetrics() Metrics {
	def := PixelMetrics()
	if a.rd.cell {
		def = CellMetrics()
	}
	m := a.theme.Metrics
	if m.Cells != a.rd.cell {
		return def
	}
	fill := func(v *float64, d float64) {
		if *v == 0 {
			*v = d
		}
	}
	fill(&m.ControlH, def.ControlH)
	fill(&m.RowH, def.RowH)
	fill(&m.HeaderH, def.HeaderH)
	fill(&m.ToolbarH, def.ToolbarH)
	fill(&m.StatusH, def.StatusH)
	fill(&m.MenuBarH, def.MenuBarH)
	fill(&m.Pad, def.Pad)
	fill(&m.Gap, def.Gap)
	fill(&m.PadSmall, def.PadSmall)
	fill(&m.DropBorder, def.DropBorder)
	fill(&m.DropDash, def.DropDash)
	fill(&m.ScrollW, def.ScrollW)
	fill(&m.ScrollHit, def.ScrollHit)
	fill(&m.ScrollInset, def.ScrollInset)
	fill(&m.ThumbMin, def.ThumbMin)
	fill(&m.CheckSize, def.CheckSize)
	fill(&m.TabH, def.TabH)
	fill(&m.TabPad, def.TabPad)
	fill(&m.ArrowW, def.ArrowW)
	fill(&m.ItemH, def.ItemH)
	fill(&m.SepH, def.SepH)
	fill(&m.PopupPad, def.PopupPad)
	fill(&m.MenuIndent, def.MenuIndent)
	fill(&m.MenuTail, def.MenuTail)
	fill(&m.PopupW, def.PopupW)
	fill(&m.MenuExtra, def.MenuExtra)
	fill(&m.BarPad, def.BarPad)
	fill(&m.LabelPad, def.LabelPad)
	fill(&m.ThumbW, def.ThumbW)
	fill(&m.ProgressH, def.ProgressH)
	fill(&m.ProgressLH, def.ProgressLH)
	fill(&m.SwitchW, def.SwitchW)
	fill(&m.DropGap, def.DropGap)
	fill(&m.ButtonMinW, def.ButtonMinW)
	fill(&m.FieldMinW, def.FieldMinW)
	fill(&m.FieldPad, def.FieldPad)
	fill(&m.DropW, def.DropW)
	fill(&m.SpinW, def.SpinW)
	fill(&m.GlyphW, def.GlyphW)
	fill(&m.TipW, def.TipW)
	fill(&m.RadioSize, def.RadioSize)
	fill(&m.TileW, def.TileW)
	fill(&m.TileH, def.TileH)
	return m
}

// ux converts a horizontal metric to device pixels: columns in cell mode,
// logical pixels otherwise.
func (a *App) ux(v float64) int32 {
	if a.rd.cell {
		return int32(math.Round(v * cellW))
	}
	return a.px(v)
}

// uy converts a vertical metric to device pixels: rows in cell mode, logical
// pixels otherwise.
func (a *App) uy(v float64) int32 {
	if a.rd.cell {
		return int32(math.Round(v * cellH))
	}
	return a.px(v)
}

// deco is a pixel-only decoration size (a corner radius, a border, a shadow,
// an inset around a highlight): v logical pixels in a window, nothing in a
// terminal, where a cell is the smallest thing there is.
func (a *App) deco(v float64) int32 {
	if a.rd.cell {
		return 0
	}
	return a.px(v)
}

// hair is the width of a one-pixel line: none in a terminal.
func (a *App) hair() int32 {
	if a.rd.cell {
		return 0
	}
	const one = 1.0
	return max(a.px(one), 1)
}

// either is v logical pixels in a window, or cellPx device pixels in a
// terminal, for the odd offset that has no metric of its own.
func (a *App) either(v float64, cellPx int32) int32 {
	if a.rd.cell {
		return cellPx
	}
	return a.px(v)
}

// Short forms of the metrics widgets ask for most, in device pixels.
func (a *App) padX() int32      { return a.ux(a.metrics().Pad) }
func (a *App) scrollW() int32   { return a.ux(a.metrics().ScrollW) }
func (a *App) scrollHit() int32 { return a.ux(a.metrics().ScrollHit) }
func (a *App) scrollOff() int32 { return a.ux(a.metrics().ScrollInset) }
func (a *App) thumbMinV() int32 { return a.uy(a.metrics().ThumbMin) }
func (a *App) thumbMinH() int32 { return a.ux(a.metrics().ThumbMin) }

func (a *App) toolbarH() int32 { return a.uy(a.metrics().ToolbarH) }
func (a *App) statusH() int32  { return a.uy(a.metrics().StatusH) }

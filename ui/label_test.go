package ui

import "testing"

// Canvas.Label names the widget drawn next, not a glyph or a row inside it.
func TestLabelNamesTheWidget(t *testing.T) {
	long := "one\ntwo\nthree"
	for _, k := range []struct {
		name string
		role Role
		draw func(c *Canvas)
	}{
		{"field", RoleEdit, func() func(*Canvas) { f := &Field{Text: "x"}; return func(c *Canvas) { f.Draw(c, 10, 10, 200) } }()},
		{"textarea", RoleEdit, func() func(*Canvas) {
			a := &TextArea{}
			return func(c *Canvas) { a.Draw(c, Rect{10, 10, 200, 100}) }
		}()},
		{"codeblock", RoleEdit, func() func(*Canvas) {
			b := NewCodeBlock(long, "go")
			return func(c *Canvas) { b.Draw(c, Rect{10, 10, 200, 100}) }
		}()},
		{"spin", RoleEdit, func() func(*Canvas) { s := &Spin{Max: 9}; return func(c *Canvas) { s.Draw(c, 10, 10, 120) } }()},
		{"combo", RoleEdit, func() func(*Canvas) {
			b := &Combo{Items: []string{"a"}}
			return func(c *Canvas) { b.Draw(c, 10, 10, 120) }
		}()},
		{"multicombo", RoleEdit, func() func(*Canvas) {
			m := &MultiCombo{Items: []string{"a"}}
			return func(c *Canvas) { m.Draw(c, 10, 10, 200) }
		}()},
		{"date", RoleEdit, func() func(*Canvas) { d := &DatePicker{}; return func(c *Canvas) { d.Draw(c, 10, 10, 200) } }()},
		{"slider", RoleSlider, func() func(*Canvas) { s := &Slider{Max: 9}; return func(c *Canvas) { s.Draw(c, 10, 10, 200) } }()},
		{"list", RoleList, func() func(*Canvas) {
			l := &List{Items: []string{"a"}}
			return func(c *Canvas) { l.Draw(c, Rect{10, 10, 200, 100}) }
		}()},
		{"tree", RoleList, func() func(*Canvas) {
			t := &Tree{Roots: []*TreeNode{{Text: "a"}}}
			return func(c *Canvas) { t.Draw(c, Rect{10, 10, 200, 100}) }
		}()},
		{"table", RoleTable, func() func(*Canvas) {
			t := &Table{Columns: []Column{{Title: "a"}}}
			return func(c *Canvas) { t.Draw(c, Rect{10, 10, 200, 100}) }
		}()},
	} {
		sim := NewSim(Config{Root: drawFunc(func(c *Canvas, r Rect) {
			c.Label("Named")
			k.draw(c)
		})}, 400, 300)
		sim.Nodes()
		sim.Frame()
		if _, ok := sim.FindNode(k.role, "Named"); !ok {
			t.Errorf("%s: label did not reach the %v node:\n%s", k.name, k.role, sim.Tree())
		}
		sim.Close()
	}
}

type drawFunc func(c *Canvas, r Rect)

func (f drawFunc) Draw(c *Canvas, r Rect) { f(c, r) }
func (drawFunc) Event(Event) bool         { return false }

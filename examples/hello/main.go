// Hello is the smallest DemiGlass app: one page, a field, a button.
package main

import (
	"log"

	"github.com/DemiCloud/DemiGlass/ui"
)

type hello struct {
	name ui.Field
}

func (h *hello) Draw(c *ui.Canvas, r ui.Rect) {
	t := c.Theme()
	x, y := r.X+c.Px(16), r.Y+c.Px(16)
	c.Text("Hello, DemiGlass", x, y, 20, true, t.Text)
	y += c.LineHeight(20, true) + c.Px(12)
	h.name.Placeholder = "Your name"
	c.Field(&h.name, x, y, c.Px(300))
	y += c.Px(44)
	c.Button("Greet", x, y, ui.ButtonAccent, func() {
		c.Say("Hello, "+h.name.Text+"!", false)
	})
}

func (h *hello) Event(e ui.Event) bool { return false }

func main() {
	app := ui.New(ui.Config{Title: "Hello", Size: ui.Size{W: 480, H: 320}})
	app.AddPage("Hello", &hello{})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

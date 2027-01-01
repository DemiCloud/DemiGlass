//go:build windows

package ui

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type uiaView struct {
	tabs  Tabs
	radio Radio
	exp   Expander
	sl    Slider
	prog  Progress
	field Field
	list  List
	dark  bool
}

func (v *uiaView) Draw(c *Canvas, r Rect) {
	v.tabs.Draw(c, Rect{X: 0, Y: 0, W: r.W, H: 40})
	c.Checkbox(10, 50, v.dark, "Dark", func() { v.dark = !v.dark })
	v.radio.Draw(c, 10, 90, 200)
	v.exp.Draw(c, 10, 170, 300)
	if v.exp.Open {
		c.Checkbox(220, 210, false, "Extra", func() {})
	}
	v.sl.Draw(c, 10, 210, 200)
	v.prog.Draw(c, 10, 250, 200)
	v.field.Draw(c, 10, 280, 200)
	v.list.Draw(c, Rect{X: 10, Y: 320, W: 200, H: 120})
}
func (v *uiaView) Event(Event) bool { return false }

// uiaScript prints one line per element below the window given by hwnd, as
// Microsoft's own UI Automation client sees it, then moves focus.
const uiaScript = `
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$root = [System.Windows.Automation.AutomationElement]::FromHandle([IntPtr][long]$env:DG_HWND)
$all = $root.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition)
foreach ($e in $all) {
	$c = $e.Current
	$p = foreach ($x in $e.GetSupportedPatterns()) { $x.ProgrammaticName -replace 'PatternIdentifiers.Pattern', '' }
	$s = ''
	$o = $null
	if ($e.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern, [ref]$o)) { $s += " selected=$($o.Current.IsSelected)" }
	if ($e.TryGetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern, [ref]$o)) { $s += " state=$($o.Current.ExpandCollapseState)" }
	if ($e.TryGetCurrentPattern([System.Windows.Automation.RangeValuePattern]::Pattern, [ref]$o)) { $s += " range=$($o.Current.Minimum)..$($o.Current.Value)..$($o.Current.Maximum)" }
	"$($c.ControlType.ProgrammaticName -replace 'ControlType.', '') '$($c.Name)' [$(($p | Sort-Object) -join ',')]$s"
}
function act($name, $pattern, $method) {
	$c = New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::NameProperty, $name)
	$e = $root.FindFirst([System.Windows.Automation.TreeScope]::Descendants, $c)
	$e.GetCurrentPattern($pattern::Pattern).$method()
}
$refs = [System.Windows.Automation.AutomationElement].Assembly.Location, [System.Windows.Automation.ControlType].Assembly.Location
Add-Type -ReferencedAssemblies $refs -TypeDefinition @'
using System;
using System.Collections.Concurrent;
using System.Runtime.InteropServices;
using System.Windows.Automation;
public static class Heard {
	public static ConcurrentQueue<string> Got = new ConcurrentQueue<string>();
	[DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
	static void Say(string what, object sender) {
		try { Got.Enqueue(what + " " + ((AutomationElement)sender).Current.Name); } catch (Exception e) { Got.Enqueue(what + " " + e.GetType().Name); }
	}
	public static void Listen(AutomationElement root) {
		int pid = root.Current.ProcessId;
		Automation.AddAutomationFocusChangedEventHandler((s, e) => {
			if (((AutomationElement)s).Current.ProcessId == pid) Say("focus", s);
		});
		Automation.AddStructureChangedEventHandler(root, TreeScope.Subtree, (s, e) => Got.Enqueue("structure " + e.StructureChangeType));
		Automation.AddAutomationEventHandler(SelectionItemPattern.ElementSelectedEvent, root, TreeScope.Subtree, (s, e) => Say("selected", s));
		Automation.AddAutomationPropertyChangedEventHandler(root, TreeScope.Subtree, (s, e) => Say(e.Property.ProgrammaticName.Split('.')[1] + "=" + e.NewValue, s),
			TogglePattern.ToggleStateProperty, ExpandCollapsePattern.ExpandCollapseStateProperty, AutomationElement.HasKeyboardFocusProperty);
	}
}
'@
[Heard]::Listen($root)
[void][Heard]::PostMessage([IntPtr][long]$env:DG_HWND, 0x100, [IntPtr]9, [IntPtr]0xF0001) # Tab, scancode 15
Start-Sleep -Milliseconds 500
act 'Beta' ([System.Windows.Automation.SelectionItemPattern]) 'Select'
act 'Red' ([System.Windows.Automation.SelectionItemPattern]) 'Select'
act 'Alice' ([System.Windows.Automation.InvokePattern]) 'Invoke'
act 'Dark' ([System.Windows.Automation.TogglePattern]) 'Toggle'
act 'More' ([System.Windows.Automation.ExpandCollapsePattern]) 'Expand'
Start-Sleep -Seconds 2
[Heard]::Got.ToArray() | ForEach-Object { "heard: $_" }
`

// The window as a real UI Automation client sees it.
func TestWin32UIAClient(t *testing.T) {
	if os.Getenv("DEMIGLASS_TEST_WINDOWS") == "" {
		t.Skip("set DEMIGLASS_TEST_WINDOWS=1 to open a hidden window")
	}
	defer func(old bool) { msaaOnly = old }(msaaOnly)
	msaaOnly = false

	v := &uiaView{
		tabs:  Tabs{Titles: []string{"Alpha", "Beta"}},
		radio: Radio{Items: []string{"Red", "Green"}, Selected: 1},
		exp:   Expander{Title: "More"},
		sl:    Slider{Min: 0, Max: 10, Value: 3},
		prog:  Progress{Value: .25},
		field: Field{Placeholder: "Name", Text: "Alice"},
		list:  List{Items: []string{"Alice", "Bob"}, Selected: 1},
	}
	v.dark = true
	a := New(Config{Title: "uia", Hidden: true, Root: v, Size: Size{W: 400, H: 500}})
	var out []byte
	var err error
	go func() {
		defer a.Quit()
		hwnd := make(chan uintptr, 1)
		a.Post(func() { hwnd <- a.win.drv.(*softBackend).driver.(*win32Backend).hwnd.Load() })
		h := <-hwnd
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "-")
		cmd.Env = append(os.Environ(), "DG_HWND="+itoa(int(h)))
		cmd.Stdin = strings.NewReader(uiaScript + "\n")
		done := make(chan struct{})
		go func() { out, err = cmd.CombinedOutput(); close(done) }()
		select {
		case <-done:
		case <-time.After(time.Minute):
			_ = cmd.Process.Kill()
			<-done
		}
		time.Sleep(200 * time.Millisecond) // the posted actions run
	}()
	if rerr := a.Run(); rerr != nil {
		t.Fatal(rerr)
	}
	got := string(out)
	t.Log("\n" + got)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"TabItem 'Alpha' [Invoke,SelectionItem] selected=True",
		"CheckBox 'Dark' [Toggle]",
		"RadioButton 'Green' [Invoke,SelectionItem] selected=True",
		"Button 'More' [ExpandCollapse,Invoke] state=Collapsed",
		"range=0..3..10",
		"range=0..25..100",
		"Edit 'Name' [Value]",
		"ListItem 'Bob' [Invoke,SelectionItem] selected=True",
		"Tab '' [Selection]",
		"List '' [Selection]",
		"heard: HasKeyboardFocusProperty=True Alpha", // focus, after Tab
		"heard: selected Beta",
		"heard: ToggleStateProperty=0 Dark",
		"heard: ExpandCollapseStateProperty=1 More",
		"heard: structure ChildrenInvalidated",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q", want)
		}
	}
	if v.tabs.Selected != 1 || v.radio.Selected != 0 || v.list.Selected != 0 || v.dark || !v.exp.Open {
		t.Errorf("after the client acted: tab %d, radio %d, row %d, dark %v, open %v",
			v.tabs.Selected, v.radio.Selected, v.list.Selected, v.dark, v.exp.Open)
	}
}

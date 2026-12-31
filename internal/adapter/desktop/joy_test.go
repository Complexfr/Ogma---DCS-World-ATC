package desktop

import (
	"testing"
)

func TestJoystick(t *testing.T) {
	j := joyState{devs: map[string]*joyDev{}}
	a, b := `\\?\HID#VID_3344&PID_0194#7&1#{x}`, `\\?\HID#VID_3344&PID_0194#9&2#{x}`
	j.Add(a, "Stick")
	j.Report(a, 1, []int{40})
	j.capture(true)
	j.Report(a, 1, []int{40, 77}) // 40: switch already on
	if _, ok := j.picked(); ok {
		t.Fatal("chosen before release")
	}
	j.Report(a, 2, nil) // another report from the same controller
	j.Report(a, 1, []int{40})
	p, ok := j.picked()
	if !ok || p.Btn != 77 || p.Name != "Stick" {
		t.Fatal(p, ok)
	}
	// First report received during binding, with a switch on.
	j.Remove(a)
	j.Add(a, "Stick")
	j.capture(true)
	j.Report(a, 1, []int{40, 3})
	j.Report(a, 1, []int{40})
	if p, _ := j.picked(); p.Btn != 3 {
		t.Fatal(p)
	}
	j.capture(false)
	j.Report(a, 1, []int{3})
	if !j.down(p) == (p.Btn == 3) {
		t.Fatal("button 3 not seen")
	}
	p.Btn = 3
	j.Remove(a)
	if j.down(p) {
		t.Fatal("button stuck after unplugging")
	}
	j.Add(b, "Stick") // another USB port
	j.Report(b, 1, []int{3})
	if !j.down(p) {
		t.Fatal("port change not handled")
	}
}

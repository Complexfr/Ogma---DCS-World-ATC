package main

import "testing"

func TestJoystick(t *testing.T) {
	j := joyState{devs: map[string]*joyDev{}}
	a, b := `\\?\HID#VID_3344&PID_0194#7&1#{x}`, `\\?\HID#VID_3344&PID_0194#9&2#{x}`
	j.add(a, "Stick")
	j.report(a, 1, []int{40})
	j.capture(true)
	j.report(a, 1, []int{40, 77}) // 40 : interrupteur déjà enclenché
	if _, ok := j.picked(); ok {
		t.Fatal("choisi avant le relâchement")
	}
	j.report(a, 2, nil) // autre rapport du même contrôleur
	j.report(a, 1, []int{40})
	p, ok := j.picked()
	if !ok || p.Btn != 77 || p.Name != "Stick" {
		t.Fatal(p, ok)
	}
	// Premier rapport reçu pendant l'affectation, avec un interrupteur enclenché.
	j.remove(a)
	j.add(a, "Stick")
	j.capture(true)
	j.report(a, 1, []int{40, 3})
	j.report(a, 1, []int{40})
	if p, _ := j.picked(); p.Btn != 3 {
		t.Fatal(p)
	}
	j.capture(false)
	j.report(a, 1, []int{3})
	if !j.down(p) == (p.Btn == 3) {
		t.Fatal("bouton 3 non vu")
	}
	p.Btn = 3
	j.remove(a)
	if j.down(p) {
		t.Fatal("bouton coincé après débranchement")
	}
	j.add(b, "Stick") // autre prise USB
	j.report(b, 1, []int{3})
	if !j.down(p) {
		t.Fatal("changement de prise non géré")
	}
}

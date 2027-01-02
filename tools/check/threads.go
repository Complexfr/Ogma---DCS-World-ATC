package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
)

// alone are the functions that may start something outside Life, or wait without it, and why
// closing Ogma does not need to know (docs/adr/0005).
var alone = map[string]string{
	"internal/app/main.go Main":                    "runs before Life, and after it",
	"internal/app/running.go start":                "the joysticks hold nothing; the models load for too long",
	"internal/app/running.go within":               "closes Ogma",
	"internal/app/core/life.go End":                "closes Ogma",
	"internal/app/logs/recorder.go LastSave":       "closes Ogma",
	"internal/app/command.go commands":             "opens a window, or closes Ogma",
	"internal/app/command.go changeConfig":         "the models load for too long",
	"internal/app/command.go untune":               "the models load for too long",
	"internal/app/voices/calibration.go TuneVoice": "looks for too long, and checks Life before it writes",
	"internal/app/voices/keying.go end":            "a fraction of a second, the end of the last word",
	"internal/app/update/updates.go Upgrade":       "closes Ogma itself",
	"internal/app/tray_windows.go menu":            "opens a window",
	"internal/app/tray_windows.go message":         "opens a window",
	"internal/app/tray_windows.go showRadios":      "waits for its window, outside the lock",
	"internal/app/tray_windows.go runTray":         "the icon: Windows ends it with the program",
}

// threads lists the locks that a panic would keep, and the background work that closing Ogma would
// not wait for. It does not see data read without any lock: the race detector does.
func threads() (locks, work []string) {
	used := map[string]bool{}
	for _, f := range goFiles() {
		app := strings.HasPrefix(f, "internal/app/")
		if !app && !strings.HasPrefix(f, "internal/domain/") || strings.HasSuffix(f, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		t, err := parser.ParseFile(set, f, nil, 0)
		if err != nil {
			locks = append(locks, err.Error())
			continue
		}
		at := func(p token.Pos) string { return fmt.Sprintf("%s:%d: ", f, set.Position(p).Line) }
		for _, x := range kept(t) {
			locks = append(locks, at(x.at)+x.why)
		}
		for _, d := range t.Decls {
			name := f + " " + nameOf(d)
			for _, x := range loose(d, sleeps(t)) {
				if used[name] = true; app && alone[name] == "" {
					work = append(work, at(x.at)+x.why)
				}
			}
		}
	}
	for n := range alone {
		if !used[n] {
			work = append(work, n+" no longer needs its exception: remove it")
		}
	}
	return
}

// nameOf is the name of a function, or of the first variable declared.
func nameOf(d ast.Decl) string {
	switch d := d.(type) {
	case *ast.FuncDecl:
		return d.Name.Name
	case *ast.GenDecl:
		for _, s := range d.Specs {
			if v, ok := s.(*ast.ValueSpec); ok {
				return v.Names[0].Name
			}
		}
	}
	return ""
}

// kept finds the locks taken without a deferred release on the next line, wherever they are taken, and
// the releases that are not deferred.
func kept(t *ast.File) (l []value) {
	good := released(t)
	ast.Inspect(t, func(n ast.Node) bool {
		x, ok := n.(*ast.CallExpr)
		if !ok || good[x] {
			return true
		}
		switch who, do := method(x); do {
		case "Lock", "RLock", "TryLock", "TryRLock":
			l = append(l, value{x.Pos(), who + "." + do + " without defer " + who + ".Unlock on the next line: use Under or core.Locked"})
		case "Unlock", "RUnlock":
			l = append(l, value{x.Pos(), who + "." + do + " without defer: a panic would keep the lock"})
		}
		return true
	})
	return
}

// released gives the locks followed by their deferred release, and every deferred release.
func released(t *ast.File) map[ast.Expr]bool {
	good := map[ast.Expr]bool{}
	ast.Inspect(t, func(n ast.Node) bool {
		var body []ast.Stmt
		switch n := n.(type) {
		case *ast.DeferStmt:
			if _, do := method(n.Call); do == "Unlock" || do == "RUnlock" {
				good[n.Call] = true
			}
		case *ast.BlockStmt:
			body = n.List
		case *ast.CaseClause:
			body = n.Body
		case *ast.CommClause:
			body = n.Body
		}
		for i := 1; i < len(body); i++ {
			x, ok := body[i-1].(*ast.ExprStmt)
			d, next := body[i].(*ast.DeferStmt)
			if !ok || !next {
				continue
			}
			who, do := method(x.X)
			if w, undo := method(d.Call); w == who && (do == "Lock" && undo == "Unlock" || do == "RLock" && undo == "RUnlock") {
				good[x.X] = true
			}
		}
		return true
	})
	return good
}

// method splits the call "a.Mu.Lock()" into "a.Mu" and "Lock".
func method(x ast.Expr) (who, do string) {
	if c, ok := x.(*ast.CallExpr); ok && len(c.Args) == 0 {
		if s, ok := c.Fun.(*ast.SelectorExpr); ok {
			return types.ExprString(s.X), s.Sel.Name
		}
	}
	return "", ""
}

// sleeps is how the file writes time.Sleep: the import may have another name.
func sleeps(t *ast.File) string {
	for _, i := range t.Imports {
		if i.Path.Value == `"time"` && i.Name != nil {
			return strings.TrimPrefix(i.Name.Name+".Sleep", "..")
		}
	}
	return "time.Sleep"
}

// loose finds what runs, or waits, without Life.
func loose(d ast.Decl, sleep string) (l []value) {
	ast.Inspect(d, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			l = append(l, value{n.Pos(), "go without Life.Go: closing Ogma would not wait for it"})
		case *ast.CallExpr:
			if types.ExprString(n.Fun) == sleep {
				l = append(l, value{n.Pos(), "time.Sleep: use Life.Pause, which ends when Ogma closes"})
			}
		}
		return true
	})
	return
}

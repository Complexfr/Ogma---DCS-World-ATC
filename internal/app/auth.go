package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/store"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
)

// ---- Page and kneeboard ---------------------------------------------------------

func (a *App) authView() map[string]any {
	c := a.cfg.Auth
	v := map[string]any{"auth": c, "saved": c.Table != "" || c.Ramrod != "" || c.Sign != ""}
	if n, err := c.Normal(); err == nil {
		ask, rep := n.Example()
		v["ask"], v["answer"] = ask, rep
		if a.e.French {
			v["ask"], v["answer"] = french.ToFrench(ask, "", nil), french.ToFrench(rep, "", nil)
		}
	} else {
		v["error"] = err.Error()
	}
	return v
}

// setAuth saves the codes; if incomplete, they are kept but turned off.
func (a *App) setAuth(c model.Auth) error {
	n, err := c.Normal()
	on := n.On
	if err != nil {
		n.On = false
	}
	if n != a.cfg.Auth {
		a.e.Codes.AuthState = model.AuthState{}
	}
	a.cfg.Auth = n
	a.apply()
	a.save()
	if on {
		return err
	}
	return nil
}

func (a *App) writeAuthBoard() error {
	a.mu.Lock()
	c := a.cfg.Auth
	a.mu.Unlock()
	c, err := c.Normal()
	if err != nil {
		return err
	}
	b, err := dcs.AuthBoard(c)
	if err != nil {
		return err
	}
	l := slices.DeleteFunc(dcs.DcsProfiles(), func(d string) bool { return !dcs.HookInstalled(d) })
	if len(l) == 0 {
		return errors.New("installe d'abord la liaison DCS")
	}
	for _, d := range l {
		p := dcs.AuthBoardPath(d)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := store.ReplaceFile(p, b); err != nil {
			return err
		}
	}
	return nil
}

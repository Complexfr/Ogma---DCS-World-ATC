package play

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
)

// Codes edits the military codes.
type Codes struct {
	*core.Base
	Settings *Settings
}

// ---- Page and kneeboard ---------------------------------------------------------

func (a *Codes) AuthView() map[string]any {
	c := a.Cfg.Auth
	v := map[string]any{"auth": c, "saved": c.Table != "" || c.Ramrod != "" || c.Sign != ""}
	if n, err := c.Normal(); err == nil {
		ask, rep := n.Example()
		v["ask"], v["answer"] = ask, rep
		if a.E.French {
			v["ask"], v["answer"] = french.ToFrench(ask, "", nil), french.ToFrench(rep, "", nil)
		}
	} else {
		v["error"] = err.Error()
	}
	return v
}

// SetAuth saves the codes; if incomplete, they are kept but turned off.
func (a *Codes) SetAuth(c model.Auth) error {
	n, err := c.Normal()
	on := n.On
	if err != nil {
		n.On = false
	}
	if n != a.Cfg.Auth {
		a.E.Codes.AuthState = model.AuthState{}
	}
	a.Cfg.Auth = n
	a.Settings.Apply()
	a.Save()
	if on {
		return err
	}
	return nil
}

func (a *Codes) WriteAuthBoard() error {
	c := core.Locked(a.State, func() model.Auth { return a.Cfg.Auth })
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

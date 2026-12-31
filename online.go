package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Online update: once a day Ogma reads version.json on the "telechargement"
// branch, or failing that the GitHub releases page. Nothing is sent, and nothing
// installs without a click.

// updateRepo is the public repository, "account/name"; empty, the check is off.
var updateRepo = "Complexfr/Ogma---DCS-World-ATC"

var (
	updateAPI = "https://api.github.com"
	updateRaw = "https://raw.githubusercontent.com"
)

const (
	updateMax    = 200 << 20
	updateBranch = "telechargement"
)

var reCommit = regexpMust(`^[0-9a-f]{40}$`)

// directLink always downloads the latest version, by hand.
func directLink() string {
	return "https://github.com/" + updateRepo + "/raw/" + updateBranch + "/Ogma.exe"
}

type release struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Page    string `json:"page"`
	url     string
	sum     string
	size    int64
}

// newer compares two versions like "1.2.3".
func newer(a, b string) bool {
	x, y := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	if len(x) != 3 || len(y) != 3 {
		return false
	}
	for i := range x {
		m, e1 := strconv.Atoi(x[i])
		n, e2 := strconv.Atoi(y[i])
		if e1 != nil || e2 != nil {
			return false
		}
		if m != n {
			return m > n
		}
	}
	return false
}

func getOnline(ctx context.Context, url string) (*http.Response, error) {
	q, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	q.Header.Set("User-Agent", "Ogma")
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		return nil, errors.New("connexion impossible")
	}
	if r.StatusCode != 200 {
		r.Body.Close()
		return nil, fmt.Errorf("réponse %s", r.Status)
	}
	return r, nil
}

// lastVersion returns the version to install, or nil if this one is up to date.
func lastVersion() (*release, error) {
	v, err := branchVersion()
	if err == nil {
		return v, nil
	}
	log.Print("version.json: ", err)
	return lastRelease()
}

// branchVersion reads the latest prepared version. The program is taken from the
// commit named by version.json: the two always go together, even if GitHub keeps
// the old file cached for a while.
func branchVersion() (*release, error) {
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	r, err := getOnline(ctx, updateRaw+"/"+updateRepo+"/"+updateBranch+"/version.json")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var j struct {
		Version string `json:"version"`
		Commit  string `json:"commit"`
		Sum     string `json:"sha256"`
		Size    int64  `json:"taille"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&j); err != nil {
		return nil, errors.New("réponse illisible")
	}
	if len(j.Sum) != 64 || !reCommit.MatchString(j.Commit) || j.Size <= 0 || j.Size >= updateMax || !newer(j.Version, "0.0.0") {
		return nil, errors.New("contenu incomplet")
	}
	if !newer(j.Version, version) {
		return nil, nil
	}
	return &release{Version: j.Version, Page: "https://github.com/" + updateRepo + "/blob/main/CHANGELOG.md",
		url: updateRaw + "/" + updateRepo + "/" + j.Commit + "/Ogma.exe", sum: j.Sum, size: j.Size}, nil
}

// lastRelease returns the published version if it is newer, otherwise nil.
func lastRelease() (*release, error) {
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	r, err := getOnline(ctx, updateAPI+"/repos/"+updateRepo+"/releases/latest")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var j struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Page   string `json:"html_url"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&j); err != nil {
		return nil, errors.New("réponse illisible")
	}
	if !newer(j.Tag, version) {
		return nil, nil
	}
	for _, x := range j.Assets {
		sum, ok := strings.CutPrefix(x.Digest, "sha256:")
		if x.Name == "Ogma.exe" && ok && len(sum) == 64 && x.Size > 0 && x.Size < updateMax {
			return &release{Version: strings.TrimPrefix(j.Tag, "v"), Notes: j.Body, Page: j.Page, url: x.URL, sum: sum, size: x.Size}, nil
		}
	}
	return nil, errors.New("la version " + strings.TrimPrefix(j.Tag, "v") + " existe, mais son programme manque sur GitHub")
}

// download writes the new version to dst after verifying its checksum.
func (v *release) download(dst string, progress func(int64)) error {
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
	defer stop()
	r, err := getOnline(ctx, v.url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return errors.New("écriture impossible dans le dossier d'Ogma")
	}
	defer os.Remove(tmp)
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h, &counter{fn: progress}), io.LimitReader(r.Body, v.size+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return errors.New("téléchargement interrompu")
	}
	if hex.EncodeToString(h.Sum(nil)) != v.sum {
		return errors.New("fichier non conforme, rien n'a été installé")
	}
	return os.Rename(tmp, dst)
}

// watchOnline looks for a new version at startup, then every day.
func (a *App) watchOnline() {
	for updateRepo != "" {
		a.mu.Lock()
		on := a.cfg.Updates
		a.mu.Unlock()
		if on {
			if err := a.lookOnline(); err != nil {
				log.Print("update check: ", err)
				time.Sleep(time.Hour) // offline at startup: retry sooner
				continue
			}
		}
		time.Sleep(24 * time.Hour)
	}
}

func (a *App) lookOnline() error {
	if updateRepo == "" {
		return errors.New("aucune adresse de mise à jour dans cette version")
	}
	v, err := lastVersion()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.upErr = ""; err != nil {
		a.upErr = "Recherche impossible : " + err.Error() + "."
		return err
	}
	if v != nil && (a.online == nil || a.online.Version != v.Version) {
		a.add("info", "Ogma "+v.Version+" est disponible. Clique sur « Installer et relancer Ogma » en haut à droite, hors d'un vol.", "")
	}
	a.online, a.looked = v, true
	return nil
}

// upgrade downloads the version found, installs it and restarts Ogma.
func (a *App) upgrade() error {
	a.mu.Lock()
	v, dst := a.online, updateFile()
	switch {
	case v == nil:
		a.mu.Unlock()
		return errors.New("aucune mise à jour à installer")
	case dst == "":
		a.mu.Unlock()
		return errors.New("mise à jour possible sous Windows seulement")
	case a.upPart > 0:
		a.mu.Unlock()
		return errors.New("mise à jour déjà en cours")
	}
	a.upPart, a.upErr = 0.001, ""
	a.mu.Unlock()
	go func() {
		err := v.download(dst, func(n int64) {
			a.mu.Lock()
			a.upPart = max(0.001, float64(n)/float64(v.size))
			a.mu.Unlock()
		})
		if err == nil {
			err = applyUpdate()
		}
		if err == nil {
			exit()
			return
		}
		log.Print("update: ", err)
		a.mu.Lock()
		a.upPart = 0
		a.upErr = "Mise à jour impossible : " + err.Error() + "."
		a.add("info", "Mise à jour impossible : "+err.Error()+".", "")
		a.mu.Unlock()
	}()
	return nil
}

// onlineView describes the update for the window (lock held).
func (a *App) onlineView() map[string]any {
	return map[string]any{"on": updateRepo != "", "version": version, "new": a.online, "looked": a.looked, "part": a.upPart, "err": a.upErr, "link": directLink()}
}

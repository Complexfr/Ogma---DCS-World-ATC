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

// Mise à jour en ligne : Ogma lit la dernière version publiée sur GitHub, une
// fois par jour. Rien n'est envoyé, et rien ne s'installe sans un clic.

// updateRepo est le dépôt public, "compte/nom" ; vide, la recherche est coupée.
var updateRepo = "Complexfr/Ogma---DCS-World-ATC"

var updateAPI = "https://api.github.com"

const updateMax = 200 << 20

type release struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Page    string `json:"page"`
	url     string
	sum     string
	size    int64
}

// newer compare deux versions « 1.2.3 ».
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

// lastRelease renvoie la version publiée si elle est plus récente, sinon nil.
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
	return nil, errors.New("version publiée sans programme vérifiable")
}

// download écrit la nouvelle version dans dst après vérification de son empreinte.
func (v *release) download(dst string, progress func(int64)) error {
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
	defer stop()
	r, err := getOnline(ctx, v.url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	tmp := dst + ".partiel"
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

// watchOnline cherche une nouvelle version au lancement, puis chaque jour.
func (a *App) watchOnline() {
	for updateRepo != "" {
		a.mu.Lock()
		on := a.cfg.Updates
		a.mu.Unlock()
		if on {
			if err := a.lookOnline(); err != nil {
				log.Print("recherche de mise à jour : ", err)
			}
		}
		time.Sleep(24 * time.Hour)
	}
}

func (a *App) lookOnline() error {
	if updateRepo == "" {
		return errors.New("aucune adresse de mise à jour dans cette version")
	}
	v, err := lastRelease()
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if v != nil && (a.online == nil || a.online.Version != v.Version) {
		a.add("info", "Ogma "+v.Version+" est disponible. Voir « Mise à jour » dans les réglages.", "")
	}
	a.online, a.looked = v, true
	return nil
}

// upgrade télécharge la version trouvée, l'installe et relance Ogma.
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
	a.upPart = 0.001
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
		log.Print("mise à jour : ", err)
		a.mu.Lock()
		a.upPart = 0
		a.add("info", "Mise à jour impossible : "+err.Error()+".", "")
		a.mu.Unlock()
	}()
	return nil
}

// onlineView décrit la mise à jour pour la fenêtre (verrou tenu).
func (a *App) onlineView() map[string]any {
	return map[string]any{"on": updateRepo != "", "version": version, "new": a.online, "looked": a.looked, "part": a.upPart}
}

// Package online looks for updates on GitHub.
package online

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

	"ogma/internal/domain/phrase"
)

// Online update: once a day Ogma reads version.json on the "telechargement"
// branch, or failing that the GitHub releases page. Nothing is sent, and nothing
// installs without a click.

// UpdateRepo is the public repository, "account/name"; empty, the check is off.
var UpdateRepo = "Complexfr/Ogma---DCS-World-ATC"

var (
	UpdateAPI = "https://api.github.com"
	UpdateRaw = "https://raw.githubusercontent.com"
)

const (
	updateMax    = 200 << 20
	updateBranch = "telechargement"
)

var reCommit = phrase.RegexpMust(`^[0-9a-f]{40}$`)

// DirectLink always downloads the latest version, by hand.
func DirectLink() string {
	return "https://github.com/" + UpdateRepo + "/raw/" + updateBranch + "/Ogma.exe"
}

type Release struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Page    string `json:"page"`
	url     string
	sum     string
	Size    int64 `json:"-"`
}

// Newer compares two versions like "1.2.3".
func Newer(a, b string) bool {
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

func Get(ctx context.Context, url string) (*http.Response, error) {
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

// LastVersion returns the version to install, or nil if this one is up to date.
func LastVersion() (*Release, error) {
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
func branchVersion() (*Release, error) {
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	r, err := Get(ctx, UpdateRaw+"/"+UpdateRepo+"/"+updateBranch+"/version.json")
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
	if len(j.Sum) != 64 || !reCommit.MatchString(j.Commit) || j.Size <= 0 || j.Size >= updateMax || !Newer(j.Version, "0.0.0") {
		return nil, errors.New("contenu incomplet")
	}
	if !Newer(j.Version, Version) {
		return nil, nil
	}
	return &Release{Version: j.Version, Page: "https://github.com/" + UpdateRepo + "/blob/main/CHANGELOG.md",
		url: UpdateRaw + "/" + UpdateRepo + "/" + j.Commit + "/Ogma.exe", sum: j.Sum, Size: j.Size}, nil
}

// lastRelease returns the published version if it is newer, otherwise nil.
func lastRelease() (*Release, error) {
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	r, err := Get(ctx, UpdateAPI+"/repos/"+UpdateRepo+"/releases/latest")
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
	if !Newer(j.Tag, Version) {
		return nil, nil
	}
	for _, x := range j.Assets {
		sum, ok := strings.CutPrefix(x.Digest, "sha256:")
		if x.Name == "Ogma.exe" && ok && len(sum) == 64 && x.Size > 0 && x.Size < updateMax {
			return &Release{Version: strings.TrimPrefix(j.Tag, "v"), Notes: j.Body, Page: j.Page, url: x.URL, sum: sum, Size: x.Size}, nil
		}
	}
	return nil, errors.New("la version " + strings.TrimPrefix(j.Tag, "v") + " existe, mais son programme manque sur GitHub")
}

// Download writes the new version to dst after verifying its checksum.
func (v *Release) Download(dst string, progress func(int64)) error {
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
	defer stop()
	r, err := Get(ctx, v.url)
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
	_, err = io.Copy(io.MultiWriter(f, h, &Counter{Fn: progress}), io.LimitReader(r.Body, v.Size+1))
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

type Counter struct {
	n  int64
	Fn func(int64) `json:"-"`
}

func (c *Counter) Write(b []byte) (int, error) { c.n += int64(len(b)); c.Fn(c.n); return len(b), nil }

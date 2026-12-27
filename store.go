package main

import (
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// Version du Microsoft Store : le même programme, rangé dans un paquet MSIX.
// Windows le signe, le met à jour et lui donne son propre dossier de données.

// bundled est le dossier des bibliothèques livrées dans le paquet ; vide hors du Store.
var bundled string

// setStore adapte Ogma au paquet : bibliothèques déjà livrées, mises à jour
// laissées au Store, réglages repris de la version téléchargée.
func setStore(exeDir, old, dir string) {
	bundled = filepath.Join(exeDir, "lib")
	updateRepo = ""
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err == nil {
		return
	}
	if _, err := os.Stat(filepath.Join(old, "config.json")); err != nil {
		return
	}
	if err := importData(old, dir); err != nil {
		log.Print("reprise des réglages : ", err)
	}
}

// importData recopie les réglages, les vols et les voix, sans toucher à
// l'original. config.json vient en dernier : une copie interrompue est refaite.
func importData(old, dir string) error {
	err := filepath.WalkDir(old, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, err := filepath.Rel(old, p)
		if err != nil {
			return err
		}
		if e.IsDir() {
			if r == "fenetre" || strings.HasPrefix(e.Name(), "lib-") || strings.HasSuffix(e.Name(), ".partiel") {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dir, r), 0o755)
		}
		if !e.Type().IsRegular() || r == "config.json" || r == "ogma.log" || strings.HasSuffix(r, ".telechargement") {
			return nil
		}
		dst := filepath.Join(dir, r)
		// Les voix ne changent jamais : un lien évite de doubler 700 Mo.
		if strings.HasPrefix(r, "modeles") && os.Link(p, dst) == nil {
			return nil
		}
		return copyFile(p, dst)
	})
	if err != nil {
		return err
	}
	return copyFile(filepath.Join(old, "config.json"), filepath.Join(dir, "config.json"))
}

func copyFile(src, dst string) error {
	i, err := os.Open(src)
	if err != nil {
		return err
	}
	defer i.Close()
	tmp := dst + ".ogma-tmp"
	o, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(o, i)
	if e := o.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

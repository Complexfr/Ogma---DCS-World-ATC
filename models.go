package main

import (
	"archive/tar"
	"compress/bzip2"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type pack struct {
	Dir, URL, Sum string
	Size          int64
	Keep          func(name string) bool
}

const ghRel = "https://github.com/k2-fsa/sherpa-onnx/releases/download/"

func suffix(l ...string) func(string) bool {
	return func(n string) bool {
		for _, s := range l {
			if strings.HasSuffix(n, s) {
				return true
			}
		}
		return false
	}
}

// Versions et empreintes figées : un fichier modifié est refusé.
var packs = map[string]pack{
	"lib": {"lib-2.0.4", ghRel + "v2.0.4/sherpa-onnx-v2.0.4-win-x64-shared-MT-Release.tar.bz2", "111d4a471e049b65137bef589837f4fdcab4d4732cc4e4a7f2412f16063d41bc", 33731595,
		suffix("/onnxruntime.dll", "/sherpa-onnx-c-api.dll")},
	"tts": {"voix-libritts", ghRel + "tts-models/vits-piper-en_US-libritts_r-medium.tar.bz2", "10dc268f3e371696d721486123e2705a9fc1faa113491979fde4d88dba1f1b1c", 82038311,
		suffix("medium.onnx", "/tokens.txt", "/MODEL_CARD")},
	"precis": {"ecoute-parakeet-0.6b-v2", ghRel + "asr-models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8.tar.bz2", "a9f4d77966a4e739464084347424dbaf284f905534cf9864b76bdeb684de4bcc", 482499464,
		suffix(".onnx", "/tokens.txt", "/README.md")},
	// Vingt-cinq langues d'Europe, dont le français et l'anglais.
	"francais": {"ecoute-parakeet-0.6b-v3", ghRel + "asr-models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8.tar.bz2", "daf34ca320386195087cf4a8fe1080b50cc3da2a5648a6a06291f69be5ca18e8", 488343609,
		suffix(".onnx", "/tokens.txt", "/README.md")},
	"voix-fr": {"voix-upmc", ghRel + "tts-models/vits-piper-fr_FR-upmc-medium.tar.bz2", "e9830a331a16f6cc5ef3116a287065e015d3495c3f56b974889a266da7f89a7f", 80422639,
		suffix("medium.onnx", "/tokens.txt", "/MODEL_CARD")},
	"leger": {"ecoute-parakeet-110m", ghRel + "asr-models/sherpa-onnx-nemo-parakeet_tdt_ctc_110m-en-36000-int8.tar.bz2", "17f945007b52ccd8b7200ffc7c5652e9e8e961dfdf479cefcabd06cf5703630b", 104337827,
		suffix(".onnx", "/tokens.txt", "/README.md")},
}

func init() {
	if runtime.GOOS != "windows" {
		packs["lib"] = pack{"lib-2.0.4", ghRel + "v2.0.4/sherpa-onnx-v2.0.4-linux-x64-shared.tar.bz2", "941e4d2617bd6cc7a57c0b5db13d1066cecaf1972c500e885bbfd754d441f4d0", 45551496, suffix("/libonnxruntime.so", "/libsherpa-onnx-c-api.so")}
	}
}

func (p pack) path(root string) string { return filepath.Join(root, "modeles", p.Dir) }
func (p pack) ready(root string) bool {
	_, err := os.Stat(filepath.Join(p.path(root), "ok"))
	return err == nil
}

type counter struct {
	n  int64
	fn func(int64)
}

func (c *counter) Write(b []byte) (int, error) { c.n += int64(len(b)); c.fn(c.n); return len(b), nil }

// fetch télécharge, vérifie puis décompresse un paquet.
func (p pack) fetch(root string, progress func(done int64, step string)) error {
	if p.ready(root) {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(root, "modeles"), 0o755); err != nil {
		return err
	}
	tmp := p.path(root) + ".telechargement"
	defer os.Remove(tmp)
	cl := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 30 * time.Second}}
	r, err := cl.Get(p.URL)
	if err != nil {
		return errors.New("téléchargement impossible, vérifie ta connexion")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("téléchargement refusé (%s)", r.Status)
	}
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h, &counter{fn: func(n int64) { progress(n, "téléchargement") }}), io.LimitReader(r.Body, p.Size+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return errors.New("téléchargement interrompu, relance-le")
	}
	if hex.EncodeToString(h.Sum(nil)) != p.Sum {
		return errors.New("fichier téléchargé non conforme, relance le téléchargement")
	}
	progress(p.Size, "décompression")
	part := p.path(root) + ".partiel"
	os.RemoveAll(part)
	if err := os.MkdirAll(part, 0o755); err != nil {
		return err
	}
	f, err = os.Open(tmp)
	if err != nil {
		return err
	}
	defer f.Close()
	t := tar.NewReader(bzip2.NewReader(f))
	for {
		e, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if e.Typeflag != tar.TypeReg || !p.Keep("/"+e.Name) {
			continue
		}
		o, err := os.Create(filepath.Join(part, filepath.Base(e.Name)))
		if err != nil {
			return err
		}
		_, err = io.Copy(o, t)
		if e := o.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(part, "ok"), []byte(p.Sum), 0o644); err != nil {
		return err
	}
	os.RemoveAll(p.path(root))
	return os.Rename(part, p.path(root))
}

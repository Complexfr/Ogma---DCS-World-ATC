package voice

import (
	"archive/tar"
	"bufio"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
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

// hearing: since 25/12/2026, the encoder of the "0.6b" models keeps its weights in
// a .weights file next to the .onnx.
var hearing = suffix(".onnx", ".weights", "/tokens.txt", "/README.md")

// Pinned versions and checksums: a modified file is refused.
var Packs = map[string]pack{
	"lib": {"lib-2.0.4", ghRel + "v2.0.4/sherpa-onnx-v2.0.4-win-x64-shared-MT-Release.tar.bz2", "111d4a471e049b65137bef589837f4fdcab4d4732cc4e4a7f2412f16063d41bc", 33731595,
		suffix("/onnxruntime.dll", "/sherpa-onnx-c-api.dll")},
	"tts": {"voice-libritts", ghRel + "tts-models/vits-piper-en_US-libritts_r-medium.tar.bz2", "10dc268f3e371696d721486123e2705a9fc1faa113491979fde4d88dba1f1b1c", 82038311,
		suffix("medium.onnx", "/tokens.txt", "/MODEL_CARD")},
	"precis": {"listen-parakeet-0.6b-v2", ghRel + "asr-models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8.tar.bz2", "32138e576b4f074155bb3c51f3a7c242c741948b5fce2c6e670cfbf43ccd4775", 482423982,
		hearing},
	// Twenty-five European languages, including French and English.
	"francais": {"listen-parakeet-0.6b-v3", ghRel + "asr-models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8.tar.bz2", "45894326b0394a80b928be7f80dad937e94275acd0ebbd8de356c95f4d539f9d", 488140948,
		hearing},
	"voix-fr": {"voice-upmc", ghRel + "tts-models/vits-piper-fr_FR-upmc-medium.tar.bz2", "e9830a331a16f6cc5ef3116a287065e015d3495c3f56b974889a266da7f89a7f", 80422639,
		suffix("medium.onnx", "/tokens.txt", "/MODEL_CARD")},
	"leger": {"listen-parakeet-110m", ghRel + "asr-models/sherpa-onnx-nemo-parakeet_tdt_ctc_110m-en-36000-int8.tar.bz2", "17f945007b52ccd8b7200ffc7c5652e9e8e961dfdf479cefcabd06cf5703630b", 104337827,
		hearing},
}

func init() {
	if runtime.GOOS != "windows" {
		Packs["lib"] = pack{"lib-2.0.4", ghRel + "v2.0.4/sherpa-onnx-v2.0.4-linux-x64-shared.tar.bz2", "941e4d2617bd6cc7a57c0b5db13d1066cecaf1972c500e885bbfd754d441f4d0", 45551496, suffix("/libonnxruntime.so", "/libsherpa-onnx-c-api.so")}
	}
}

// Path gives the folder of the pack, wherever an older version left it.
func (p pack) Path(root string) string {
	for _, d := range []string{"models", store.OldNames["models"]} {
		for _, n := range []string{p.Dir, store.OldNames[p.Dir]} {
			if f := filepath.Join(root, d, n); n != "" && store.Exists(filepath.Join(f, "ok")) {
				return f
			}
		}
	}
	return filepath.Join(store.DataPath(root, "models"), p.Dir)
}

func (p pack) Ready(root string) bool {
	_, err := os.Stat(filepath.Join(p.Path(root), "ok"))
	return err == nil
}

var (
	errOther    = errors.New("ton réseau ou ton antivirus a remplacé le fichier par autre chose, essaie une autre connexion")
	ErrReplaced = errors.New("ce modèle vient d'être remplacé par son éditeur, mets Ogma à jour ou réessaie demain")
)

// packsURL gives the up-to-date checksums. When a publisher replaces a file,
// fixing this list is enough: Ogma copies already installed read it again.
// Versions up to 0.47.1 read assets/paquets.json, the same list with "taille" for
// the size: keep both files on main, TestPackList compares them.
var packsURL = "https://raw.githubusercontent.com/" + online.UpdateRepo + "/main/assets/packages.json"

type packSum struct {
	URL  string `json:"url"`
	Sum  string `json:"sha256"`
	Size int64  `json:"size"`
}

// Current applies the online list to pack k; with no answer, or if the line looks
// wrong, the program's own values stay.
func (p pack) Current(k string) pack {
	if k == "lib" && runtime.GOOS != "windows" {
		return p
	}
	ctx, stop := context.WithTimeout(context.Background(), config.Online.PackList)
	defer stop()
	r, err := online.Get(ctx, packsURL)
	if err != nil {
		return p
	}
	defer r.Body.Close()
	var l map[string]packSum
	if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&l) != nil {
		return p
	}
	n := l[k]
	if !strings.HasPrefix(n.URL, ghRel) || len(n.Sum) != 64 || n.Size <= 0 || n.Size > 1<<30 {
		return p
	}
	p.URL, p.Sum, p.Size = n.URL, n.Sum, n.Size
	return p
}

// Fetch downloads, checks then unpacks a pack.
func (p pack) Fetch(root string, progress func(done int64, step string)) error {
	if p.Ready(root) {
		return nil
	}
	if err := os.MkdirAll(store.DataPath(root, "models"), 0o755); err != nil {
		return err
	}
	tmp := p.Path(root) + ".download"
	defer os.Remove(tmp)
	cl := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: config.Online.Answer}}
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
	body := bufio.NewReader(r.Body)
	head, _ := body.Peek(3)
	got, err := io.Copy(io.MultiWriter(f, h, &online.Counter{Fn: func(n int64) { progress(n, "téléchargement") }}), io.LimitReader(body, p.Size+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return errors.New("téléchargement interrompu, relance-le")
	}
	if hex.EncodeToString(h.Sum(nil)) != p.Sum {
		log.Printf("models: %s refused, %d bytes received out of %d expected, %d announced, start %q", p.Dir, got, p.Size, r.ContentLength, head)
		if string(head) != "BZh" {
			return errOther
		}
		if r.ContentLength > 0 && r.ContentLength != p.Size {
			return ErrReplaced
		}
		return errors.New("fichier abîmé pendant le téléchargement, relance-le")
	}
	progress(p.Size, "décompression")
	part := p.Path(root) + ".part"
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
	os.RemoveAll(p.Path(root))
	return os.Rename(part, p.Path(root))
}

// VoicePacks lists the packs a speech recognition model needs.
func VoicePacks(model string) []string {
	l := []string{"lib", "tts", model}
	if model == "francais" {
		l = append(l, "voix-fr")
	}
	return l
}

func Wav(pcm []float32, rate int) []byte {
	b := []byte("RIFF")
	le := binary.LittleEndian
	n := uint32(len(pcm) * 2)
	b = le.AppendUint32(b, 36+n)
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(le.AppendUint16(b, 1), 1)
	b = le.AppendUint32(le.AppendUint32(b, uint32(rate)), uint32(rate*2))
	b = le.AppendUint16(le.AppendUint16(b, 2), 16)
	b = le.AppendUint32(append(b, "data"...), n)
	for _, x := range pcm {
		b = le.AppendUint16(b, uint16(int16(geo.Clamp(float64(x), -1, 1)*32767)))
	}
	return b
}

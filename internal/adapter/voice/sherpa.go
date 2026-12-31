// Package voice recognises and speaks, on this PC, with sherpa-onnx.
package voice

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/store"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// Direct binding to the sherpa-onnx v2.0.4 C API (without cgo). The structs follow
// c-api.h of that exact version: any library update requires checking them again
// (see sherpa_test.go).

type cstr = *byte

type cTransducer struct{ encoder, decoder, joiner cstr }
type cWhisper struct {
	encoder, decoder, language, task cstr
	tail, tokTs, segTs               int32
}
type cCanary struct {
	encoder, decoder, src, tgt cstr
	pnc                        int32
}
type cCohere struct {
	encoder, decoder, language cstr
	punct, itn                 int32
}
type cMoonshine struct{ pre, enc, uncached, cached, merged cstr }
type cLM struct {
	model cstr
	scale float32
}
type cSense struct {
	model, language cstr
	itn             int32
}
type cFunASR struct {
	encoder, llm, embedding, tokenizer, system, user cstr
	maxNew                                           int32
	temperature, topP                                float32
	seed                                             int32
	language                                         cstr
	itn                                              int32
	hotwords                                         cstr
}
type cQwen struct {
	conv, encoder, decoder, tokenizer cstr
	maxTotal, maxNew                  int32
	temperature, topP                 float32
	seed                              int32
	hotwords                          cstr
}
type cOfflineModel struct {
	transducer         cTransducer
	paraformer         cstr
	nemoCTC            cstr
	whisper            cWhisper
	tdnn               cstr
	tokens             cstr
	numThreads, debug  int32
	provider           cstr
	modelType          cstr
	modelingUnit       cstr
	bpeVocab           cstr
	telespeech         cstr
	sense              cSense
	moonshine          cMoonshine
	fireRed            [2]cstr
	dolphin, zipformer cstr
	canary             cCanary
	wenet, omni, medas cstr
	funasr             cFunASR
	fireRedCTC         cstr
	qwen               cQwen
	cohere             cCohere
	w2v, kaldi         cstr
}
type cRecognizerConfig struct {
	sampleRate, featureDim int32
	model                  cOfflineModel
	lm                     cLM
	decoding               cstr
	maxActive              int32
	hotwordsFile           cstr
	hotwordsScore          float32
	ruleFsts, ruleFars     cstr
	blankPenalty           float32
	hr                     [3]cstr
	ctcGraph               cstr
	ctcMaxActive           int32
}
type cResult struct {
	text cstr
	rest [15]uintptr
}
type cVits struct {
	model, lexicon, tokens, dataDir cstr
	noise, noiseW, length           float32
	dictDir                         cstr
}
type cTTSModel struct {
	vits              cVits
	numThreads, debug int32
	provider          cstr
	// Other model families, unused: filled with zeros.
	others [352]byte
}
type cTTSConfig struct {
	model        cTTSModel
	ruleFsts     cstr
	maxSentences int32
	ruleFars     cstr
	silence      float32
}
type cGenConfig struct {
	silence, speed float32
	sid            int32
	refAudio       *float32
	refLen, refSR  int32
	refText        cstr
	steps          int32
	extra          cstr
	codepoints     *int32
	lens           *int32
	sentences      int32
	tokens         uintptr
	tokensLens     *int32
	tokensN        int32
}
type cAudio struct {
	samples *float32
	n, rate int32
}

var sh struct {
	once          sync.Once
	err           error
	createRec     func(*cRecognizerConfig) uintptr
	destroyRec    func(uintptr)
	createStream  func(uintptr) uintptr
	hotStream     func(uintptr, cstr) uintptr
	destroyStream func(uintptr)
	accept        func(uintptr, int32, *float32, int32)
	decode        func(uintptr, uintptr)
	result        func(uintptr) *cResult
	destroyResult func(*cResult)
	createTTS     func(*cTTSConfig) uintptr
	destroyTTS    func(uintptr)
	generate      func(uintptr, cstr, *cGenConfig, uintptr, uintptr) *cAudio
	destroyAudio  func(*cAudio)
}

func LoadSherpa(dir string) error {
	sh.once.Do(func() {
		names := []string{"onnxruntime.dll", "sherpa-onnx-c-api.dll"}
		if runtime.GOOS != "windows" {
			names = []string{"libonnxruntime.so", "libsherpa-onnx-c-api.so"}
		}
		var h uintptr
		for _, n := range names {
			// Full path: Windows sometimes ships an older onnxruntime.dll in System32, which
			// must not be loaded.
			if h, sh.err = desktop.OpenLib(filepath.Join(dir, n)); sh.err != nil {
				return
			}
		}
		reg := func(p any, n string) { purego.RegisterLibFunc(p, h, n) }
		reg(&sh.createRec, "SherpaOnnxCreateOfflineRecognizer")
		reg(&sh.destroyRec, "SherpaOnnxDestroyOfflineRecognizer")
		reg(&sh.createStream, "SherpaOnnxCreateOfflineStream")
		reg(&sh.hotStream, "SherpaOnnxCreateOfflineStreamWithHotwords")
		reg(&sh.destroyStream, "SherpaOnnxDestroyOfflineStream")
		reg(&sh.accept, "SherpaOnnxAcceptWaveformOffline")
		reg(&sh.decode, "SherpaOnnxDecodeOfflineStream")
		reg(&sh.result, "SherpaOnnxGetOfflineStreamResult")
		reg(&sh.destroyResult, "SherpaOnnxDestroyOfflineRecognizerResult")
		reg(&sh.createTTS, "SherpaOnnxCreateOfflineTts")
		reg(&sh.destroyTTS, "SherpaOnnxDestroyOfflineTts")
		reg(&sh.generate, "SherpaOnnxOfflineTtsGenerateWithConfig")
		reg(&sh.destroyAudio, "SherpaOnnxDestroyOfflineTtsGeneratedAudio")
	})
	return sh.err
}

func cs(s string) cstr { b := append([]byte(s), 0); return &b[0] }

func goStr(p cstr) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// Recognizer transcribes a whole phrase.
type Recognizer struct {
	h     uintptr    // 0 once freed
	mu    sync.Mutex // held for a whole transcription, and to free the model
	hot   bool
	words atomic.Pointer[string] // expected words, separated by slashes
	Tune  Tune                   // tuning to the player's voice
}

// Expect gives the words to favour: callsign, airfields, points, phraseology. It does
// not wait for a transcription in progress.
func (r *Recognizer) Expect(l []string) {
	s := strings.Join(l, "/")
	r.words.Store(&s)
}

// Expected gives back the words of Expect, separated by slashes.
func (r *Recognizer) Expected() string {
	if s := r.words.Load(); s != nil {
		return *s
	}
	return ""
}

// Close frees the model after the transcription in progress. The next ones hear
// nothing.
func (r *Recognizer) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.h != 0 {
		sh.destroyRec(r.h)
		r.h = 0
	}
}

// Retire frees the model a little later: a phrase just recorded may be about to use it.
func (r *Recognizer) Retire() { time.AfterFunc(5*time.Second, r.Close) }

// bpeVocab writes the vocabulary in the format the library expects, from
// tokens.txt: each piece and its rank.
func bpeVocab(dir string) (string, error) {
	f := filepath.Join(dir, "bpe.vocab")
	if _, err := os.Stat(f); err == nil {
		return f, nil
	}
	b, err := os.ReadFile(filepath.Join(dir, "tokens.txt"))
	if err != nil {
		return "", err
	}
	var o strings.Builder
	for i, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if k := strings.LastIndexByte(l, ' '); k > 0 {
			fmt.Fprintf(&o, "%s\t%d\n", l[:k], -i)
		}
	}
	return f, store.ReplaceFile(f, []byte(o.String()))
}

func NewRecognizer(dir string, threads int) (*Recognizer, error) {
	return NewTuned(dir, threads, BenchBlank)
}

func NewTuned(dir string, threads int, blank float32) (*Recognizer, error) {
	c := &cRecognizerConfig{sampleRate: 16000, featureDim: 80, decoding: cs("greedy_search"), maxActive: 4}
	m, hot := &c.model, false
	m.numThreads, m.provider = int32(threads), cs("cpu")
	m.tokens = cs(filepath.Join(dir, "tokens.txt"))
	if _, err := os.Stat(filepath.Join(dir, "encoder.int8.onnx")); err == nil {
		m.transducer = cTransducer{cs(filepath.Join(dir, "encoder.int8.onnx")), cs(filepath.Join(dir, "decoder.int8.onnx")), cs(filepath.Join(dir, "joiner.int8.onnx"))}
		m.modelType = cs("nemo_transducer")
		// Beam search: it makes it possible to favour the expected words.
		if v, err := bpeVocab(dir); err == nil {
			c.decoding, c.hotwordsScore = cs(benchDecoding), 1.5
			c.maxActive, c.blankPenalty = benchActive, blank
			m.modelingUnit, m.bpeVocab = cs("bpe"), cs(v)
			hot = true
		}
	} else {
		m.nemoCTC = cs(filepath.Join(dir, "model.int8.onnx"))
	}
	h := sh.createRec(c)
	runtime.KeepAlive(c)
	if h == 0 {
		return nil, errors.New("le modèle de reconnaissance vocale n'a pas pu être chargé")
	}
	return &Recognizer{h: h, hot: hot}, nil
}

// Transcribe listens to the player, with their tuning.
func (r *Recognizer) Transcribe(pcm []float32, rate int) string {
	return r.Raw(r.Tune.Prepare(pcm, rate), rate)
}

func (r *Recognizer) Raw(pcm []float32, rate int) string {
	if len(pcm) == 0 {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.h == 0 {
		return ""
	}
	var s uintptr
	if words := r.Expected(); r.hot && words != "" {
		s = sh.hotStream(r.h, cs(words))
	}
	if s == 0 {
		s = sh.createStream(r.h)
	}
	defer sh.destroyStream(s)
	sh.accept(s, int32(rate), &pcm[0], int32(len(pcm)))
	sh.decode(r.h, s)
	res := sh.result(s)
	if res == nil {
		return ""
	}
	defer sh.destroyResult(res)
	x := goStr(res.text)
	if len(x) < 8 && fillers[strings.Trim(strings.ToLower(x), " .,!?")] && steady(pcm) {
		return "" // mic noise mistaken for a word
	}
	return x
}

// Synth is the synthetic voice.
type Synth struct {
	h  uintptr
	fr atomic.Pointer[Synth] // French voice, if loaded
	mu sync.Mutex
}

// HasFrench tells whether the French voice is loaded.
func (s *Synth) HasFrench() bool { return s.fr.Load() != nil }

// AddFrench gives the French voice.
func (s *Synth) AddFrench(fr *Synth) { s.fr.Store(fr) }

func NewSynth(dir string, threads int) (*Synth, error) {
	l, _ := filepath.Glob(filepath.Join(dir, "*.onnx"))
	if len(l) == 0 {
		return nil, errors.New("la voix de synthèse est absente")
	}
	return NewSynthFile(dir, filepath.Base(l[0]), threads)
}

func NewSynthFile(dir, file string, threads int) (*Synth, error) {
	c := &cTTSConfig{maxSentences: 1, silence: 0.25}
	v := &c.model.vits
	v.model, v.tokens = cs(filepath.Join(dir, file)), cs(filepath.Join(dir, "tokens.txt"))
	v.noise, v.noiseW, v.length = 0.4, 0.6, 1
	c.model.numThreads, c.model.provider = int32(threads), cs("cpu")
	h := sh.createTTS(c)
	runtime.KeepAlive(c)
	if h == 0 {
		return nil, errors.New("la voix de synthèse n'a pas pu être chargée")
	}
	return &Synth{h: h}, nil
}

// Speak says a displayed message; a negative voice is French.
func (s *Synth) Speak(text string, voice int, speed float32) ([]float32, int) {
	if fr := s.fr.Load(); voice < 0 && fr != nil {
		return fr.sayFr(text, -voice-1, speed)
	}
	return s.Say(phrase.Spoken(text), max(voice, 0), speed)
}

func (s *Synth) Say(text string, voice int, speed float32) ([]float32, int) {
	var cps, lens []int32
	for _, sen := range nlu.Phonemize(text) {
		cps = append(cps, sen...)
		lens = append(lens, int32(len(sen)))
	}
	return s.SayPhonemes(cps, lens, voice, speed)
}

func (s *Synth) SayPhonemes(cps, lens []int32, voice int, speed float32) ([]float32, int) {
	if len(cps) == 0 {
		return nil, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g := &cGenConfig{silence: 0.25, speed: speed, sid: int32(voice), codepoints: &cps[0], lens: &lens[0], sentences: int32(len(lens))}
	a := sh.generate(s.h, cs(""), g, 0, 0)
	runtime.KeepAlive(g)
	if a == nil {
		return nil, 0
	}
	defer sh.destroyAudio(a)
	if a.n <= 0 {
		return nil, 0
	}
	return append([]float32(nil), unsafe.Slice(a.samples, a.n)...), int(a.rate)
}

var benchDecoding, benchActive, BenchBlank = "greedy_search", int32(4), float32(1)

var fillers = map[string]bool{"yeah": true, "uh": true, "um": true, "okay": true, "ok": true, "mm": true, "mhm": true, "hmm": true, "yes": true, "no": true, "oh": true, "so": true, "right": true, "i": true, "you": true, "thank you": true, "bye": true, "hey": true}

// steady tells whether the sound level does not vary: nobody spoke.
func steady(a []float32) bool {
	n := max(1, len(a)/20)
	var l []float64
	for i := 0; i+n <= len(a); i += n {
		e := 0.0
		for _, v := range a[i : i+n] {
			e += float64(v) * float64(v)
		}
		l = append(l, math.Sqrt(e/float64(n)))
	}
	if len(l) == 0 {
		return true
	}
	sort.Float64s(l)
	return l[len(l)-1] < 0.0015 || l[len(l)-1] < 3*l[len(l)/4]
}

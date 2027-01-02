package radio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"ogma/internal/adapter/llm"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// Aid asks a language model what a message means, when ATC is not sure of it. The model only
// proposes: ATC has it confirmed (docs/adr/0012). Off unless the player turns it on.
type Aid struct {
	*core.Base
	Recorder *logs.Recorder
	Crew     *Crew
	Make     func(c core.Config, key string) (core.Interpreter, error) // connects the model of the settings

	model core.Interpreter // nil if the option is off, or not ready
	with  aidWith
	turn  int             // grows each time the model changes, or is turned off: an older answer does not count
	ctx   context.Context // ends with this model: what it is being asked stops at once
	stop  context.CancelFunc
	why   string // why it is not ready, see aidWords
	key   aidKey
	asked []time.Time // questions of the last hour
	told  map[string]time.Time
}

// aidWith is what the model was connected with.
type aidWith struct {
	on                    bool
	via, name, url, given string
}

// aidKey is the key of a service. It is only ever sent to that one.
type aidKey struct {
	Origin string `json:"origin"`
	Key    string `json:"key"`
}

const (
	aidFile = "aid-key.bin"
	aidEnv  = "OGMA_AI_KEY" // for those who do not want the key kept in a file

	AidAnthropic = "anthropic"
	AidCustom    = "custom"
)

// aidWords says what goes wrong, in the window.
var aidWords = map[string]string{
	"nokey":   "clé absente",
	"key":     "le service refuse la clé",
	"model":   "modèle introuvable, vérifie son nom",
	"quota":   "quota ou crédit épuisé",
	"address": "adresse refusée, il faut https, sauf pour un modèle sur ce PC",
	"late":    "réponse trop lente",
	"network": "service injoignable",
	"refused": "le service refuse la demande",
	"reply":   "réponse inutilisable",
}

// MakeInterpreter connects the service of the settings.
func MakeInterpreter(c core.Config, key string) (core.Interpreter, error) {
	if c.AidVia == AidCustom {
		if _, err := llm.Origin(c.AidURL); err != nil {
			return nil, err
		}
		if c.AidModel == "" {
			return nil, &llm.Failure{Why: "model"}
		}
		return &llm.Compatible{URL: c.AidURL, Model: c.AidModel, Key: key}, nil
	}
	if key == "" {
		return nil, &llm.Failure{Why: "nokey"}
	}
	return &llm.Anthropic{Model: c.AidModel, Key: key}, nil
}

// Load reads the key kept on this PC, and connects the model.
func (a *Aid) Load() {
	if b, err := os.ReadFile(store.DataPath(a.Dir, aidFile)); err == nil {
		if b, err = store.Unprotect(b); err != nil || json.Unmarshal(b, &a.key) != nil {
			log.Print("aid: the key cannot be read")
		}
	}
	a.Connect()
}

// Connect follows the settings (lock held).
func (a *Aid) Connect() {
	c := &a.Cfg
	if c.AidVia != AidCustom {
		c.AidVia = AidAnthropic
	}
	c.AidModel, c.AidURL = strings.TrimSpace(c.AidModel), strings.TrimSpace(c.AidURL)
	with := aidWith{c.Aid, c.AidVia, c.AidModel, c.AidURL, a.keyFor(a.origin())}
	if a.stop != nil && with == a.with {
		return // another setting
	}
	if a.stop != nil {
		a.stop()
	}
	a.ctx, a.stop = context.WithCancel(a.Life.Context())
	a.model, a.why, a.told, a.with = nil, "", nil, with
	a.turn++
	if !c.Aid {
		return
	}
	m, err := a.Make(*c, a.with.given)
	if err != nil {
		a.why = llm.WhyOf(err)
		return
	}
	a.model = m
}

// origin is the service of the settings, empty if its address is refused.
func (a *Aid) origin() string {
	if a.Cfg.AidVia == AidCustom {
		o, _ := llm.Origin(a.Cfg.AidURL)
		return o
	}
	return llm.AnthropicURL
}

// keyFor gives the key of a service: a key entered for another one stays here. The one of the variable is
// for Anthropic only: nothing says which other service it would belong to.
func (a *Aid) keyFor(origin string) string {
	if origin != "" && a.key.Origin == origin {
		return a.key.Key
	}
	if origin == llm.AnthropicURL {
		return os.Getenv(aidEnv)
	}
	return ""
}

// SetKey keeps the key of the service of the settings, or forgets it if it is empty (lock held).
func (a *Aid) SetKey(key string) error {
	if key = strings.TrimSpace(key); key == "" {
		a.key = aidKey{}
		err := store.Remove(a.Dir, aidFile)
		a.Connect()
		return logs.Cleared(err)
	}
	k := aidKey{a.origin(), key}
	if k.Origin == "" {
		return errors.New("donne d'abord l'adresse du service")
	}
	if len(key) > 1000 || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return errors.New("cette clé n'est pas valable")
	}
	b, _ := json.Marshal(k)
	b, err := store.Protect(b)
	if err == nil {
		err = store.ReplaceFile(store.DataPath(a.Dir, aidFile), b)
	}
	if err != nil && k.Origin != llm.AnthropicURL {
		return errors.New("la clé n'a pas pu être gardée")
	}
	if err != nil {
		return fmt.Errorf("la clé n'a pas pu être gardée : donne-la par la variable %s", aidEnv)
	}
	a.key = k
	a.Connect()
	return nil
}

// Secrets are the keys known, used or not: what leaves this PC is searched for them (lock held).
func (a *Aid) Secrets() []string { return []string{a.key.Key, os.Getenv(aidEnv)} }

// AidView is what the window shows of the option. The key itself is never in it.
type AidView struct {
	Key   bool   `json:"key"`   // a key is known for this service
	Model string `json:"model"` // used if the field is empty
	Why   string `json:"why"`   // why it does not work
	Here  bool   `json:"here"`  // the model runs on this PC: nothing leaves it
}

// View describes the option for the window (lock held).
func (a *Aid) View() AidView {
	v := AidView{Key: a.keyFor(a.origin()) != "", Why: aidWords[a.why], Here: a.Cfg.AidVia == AidCustom && llm.Here(a.Cfg.AidURL)}
	if a.Cfg.AidVia != AidCustom {
		v.Model = llm.AnthropicModel
	}
	return v
}

// Ask sends a message that ATC is not sure of to the model. True if the engine will be told, in
// config.Aid.Wait at most (lock held).
func (a *Aid) Ask(d desk.Doubt) bool {
	if a.model == nil || d.P != a.Own() || a.Crew.Duty.Quiet || a.Talking || a.Standby() || a.E.IsHeld(pilotSvc(d.P)) {
		return false
	}
	now := time.Now()
	for len(a.asked) > 0 && now.Sub(a.asked[0]) > time.Hour {
		a.asked = a.asked[1:]
	}
	if len(a.asked) >= config.Aid.PerHour {
		return false
	}
	w := wonder{d: d, e: a.E, epoch: a.Epoch, press: a.Last.Press, at: now, said: a.Recorder.Said, turn: a.turn}
	m, q, until := a.model, AidQuestion(d), a.ctx
	ok := a.Life.Go(func() {
		ctx, stop := context.WithTimeout(until, config.Aid.Wait)
		defer stop()
		in, err := m.Choose(ctx, q)
		a.Under(func() { a.answered(w, in, err) })
	})
	if ok {
		a.asked = append(a.asked, now)
	}
	return ok
}

// wonder is a question being asked, and what was going on then.
type wonder struct {
	d     desk.Doubt
	e     *atc.Engine
	epoch int
	press time.Time
	at    time.Time
	said  int // number of the message in the recording
	turn  int // of the model asked
}

// AidQuestion is all that leaves this PC. tools/doubt measures the models with it.
func AidQuestion(d desk.Doubt) llm.Question {
	q := llm.Question{Text: d.Heard, Phase: d.P.Phase, Station: phrase.Or(d.P.Svc, d.P.Hail), Ground: d.Ground, Air: d.Air}
	for _, in := range d.Choices {
		q.Choices = append(q.Choices, llm.Choice{ID: in, Means: phrase.Intents[in].Ask, Examples: nlu.Examples(in)})
	}
	return q
}

// answered gives the answer to the engine, unless the pilot has moved on (lock held).
func (a *Aid) answered(w wonder, in string, err error) {
	if a.Life.Over() {
		return
	}
	took := time.Since(w.at).Milliseconds()
	switch {
	case w.turn != a.turn: // turned off meanwhile, even for a moment, or changed for another one: ATC asks by itself
		log.Print("aid: the settings have changed, the answer does not count")
		in = ""
	case err != nil:
		log.Printf("aid: no answer, %s, %d ms", llm.WhyOf(err), took)
		a.complain(llm.WhyOf(err))
	case in == "":
		log.Printf("aid: nothing proposed, %d ms", took)
	default:
		log.Printf("aid: %s proposed, %d ms", in, took)
	}
	p := w.d.P
	still := a.E == w.e && a.Epoch == w.epoch && a.Last.Press.Equal(w.press) && !a.Talking && !a.Standby() && !a.E.IsHeld(pilotSvc(p)) && a.Reaches(p)
	a.Recorder.RecAid(w.said, in, still)
	if !still || !a.E.Settle(w.d, in) {
		log.Print("aid: dropped, the pilot has moved on")
	}
}

// complain tells the player what goes wrong, but not at every message (lock held).
func (a *Aid) complain(why string) {
	if time.Since(a.told[why]) < config.Aid.WarnAt {
		return
	}
	if a.told == nil {
		a.told = map[string]time.Time{}
	}
	a.told[why] = time.Now()
	a.Add("info", "Aide IA : "+aidWords[why]+".", "")
}

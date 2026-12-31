package app

import (
	"math"
	"strings"
	"time"

	"ogma/internal/adapter/desktop"
)

// "Why doesn't ATC answer" diagnosis: Ogma follows your last transmission from the
// microphone to the answer, and checks every step. The first failure found is the
// most likely cause.

// attempt is your last transmission (App lock).
type attempt struct {
	press  time.Time // key pressed
	why    string    // nobody was listening, or message not received
	short  bool      // key released too soon
	empty  bool      // nothing recognised
	weak   bool      // almost no sound
	heard  string    // recognised text
	missed bool      // recognised, but not understood
	answer time.Time // ATC answered
}

const (
	diagOK   = "ok"
	diagWarn = "attention"
	diagBad  = "panne"
	diagIdle = "attente"
)

type finding struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	Text  string `json:"text"`
	Raw   string `json:"raw,omitempty"` // phrase heard, never translated
	Fix   string `json:"fix,omitempty"`
	Go    string `json:"go,omitempty"` // page or command that fixes the problem
}

type diagnosis struct {
	State string    `json:"state"`
	Main  string    `json:"main"` // most likely cause, empty otherwise
	List  []finding `json:"list"`
	Trial string    `json:"trial"` // step of the assistant's radio check
}

// rmsOf measures the sound level, from 0 to 1.
func rmsOf(pcm []float32) float64 {
	s := 0.0
	for _, x := range pcm {
		s += float64(x) * float64(x)
	}
	return math.Sqrt(s / float64(max(1, len(pcm))))
}

const weakSound = 0.0025 // below this level, the microphone is muted or wrongly chosen

// diagnose goes through every step (lock held).
func (a *App) diagnose(now time.Time) diagnosis {
	t := a.last
	fresh := !t.press.IsZero() && now.Sub(t.press) < 10*time.Minute
	srs := !a.alone()
	l := []finding{}
	add := func(id, name, state, text, fix, page string) {
		l = append(l, finding{ID: id, Name: name, State: state, Text: text, Fix: fix, Go: page})
	}

	// Voices and recognition.
	switch v := a.voiceOK; {
	case v == "prête":
		add("voix", "Voix", diagOK, "Installées.", "", "")
	case v == "téléchargement", v == "chargement":
		add("voix", "Voix", diagWarn, "En cours d'installation.", "Attends la fin : Ogma ne t'entend pas encore.", "")
	case strings.HasPrefix(v, "erreur"):
		add("voix", "Voix", diagBad, "L'installation a échoué.", "Relance le téléchargement. Si l'erreur revient, essaie une autre connexion.", "voix")
	default:
		add("voix", "Voix", diagBad, "Pas installées : Ogma ne peut ni t'entendre ni parler.", "Télécharge-les, une seule fois.", "voix")
	}

	// Microphone and key.
	switch {
	case srs && !a.sh.net.Linked():
		add("srs", "SRS", diagBad, "Ogma n'est pas connecté au serveur SRS.", "Connecte SRS à ton serveur, puis vérifie l'adresse sur l'accueil.", "accueil")
	case srs:
		add("srs", "SRS", diagOK, "Connecté. Ogma t'entend par SRS, pas par ton micro.", "", "")
	case a.micErr != "" || a.mic == nil:
		add("micro", "Micro", diagBad, "Aucun micro utilisable.", "Branche-le ou choisis-en un autre. Vérifie aussi que Windows autorise les applications à utiliser le micro.", "mic")
	case fresh && t.empty && t.weak:
		add("micro", "Micro", diagBad, "Il n'a presque rien capté.", "Coupe-t-il le son par un bouton ? Sinon, choisis un autre appareil et regarde le niveau bouger quand tu parles.", "mic")
	case fresh && t.empty:
		add("micro", "Micro", diagWarn, "Du son, mais aucune parole reconnue.", "Parle plus près du micro, sans musique ni ventilateur à côté.", "mic")
	default:
		add("micro", "Micro", diagOK, "Prêt.", "", "")
	}
	if !srs {
		keys := a.cfg.PTT != (desktop.PTT{}) || a.cfg.JoyPTT != (desktop.PTT{})
		if p := a.srsProfile(); p != nil && len(p.Binds) > 0 {
			keys = true
		}
		switch {
		case !keys:
			add("touche", "Touche pour parler", diagBad, "Aucune.", "Choisis un bouton de joystick ou une touche du clavier.", "mic")
		case t.press.IsZero():
			add("touche", "Touche pour parler", diagIdle, "Pas encore utilisée depuis le lancement.", "Appuie dessus, parle, puis relâche. Si rien ne change ici, choisis-la de nouveau.", "mic")
		case fresh && t.short:
			add("touche", "Touche pour parler", diagWarn, "Relâchée trop vite.", "Garde-la enfoncée jusqu'au dernier mot.", "")
		default:
			add("touche", "Touche pour parler", diagOK, "Reconnue.", "", "")
		}
	}

	// DCS and radios.
	if a.cfg.Source == "dcs" {
		color, text, help := a.dcsState()
		s, page := diagOK, ""
		if color == "orange" {
			s = diagWarn
		} else if color == "rouge" {
			s = diagBad
		}
		if !a.hooked && s != diagOK {
			page = "liaison"
		}
		add("dcs", "DCS", s, text+".", help, page)
	}
	if a.standby() {
		add("autre", "Contrôle", diagWarn, "Un autre Ogma contrôle déjà.", "Parle-lui sur sa fréquence : le tien reste muet et prend le relais s'il se coupe.", "")
	}
	tuned, on := a.tuned()
	switch {
	case srs:
	case fresh && t.why != "":
		add("frequence", "Fréquence", diagBad, "Non reçu : "+t.why, "Règle ta radio sur une fréquence de l'ATC. Elles sont dans « Fréquences et radios ».", "freq")
	case on && len(tuned) == 0:
		add("frequence", "Fréquence", diagBad, "Radio du cockpit éteinte.", "Allume-la et règle une fréquence de l'ATC.", "freq")
	case on && len(a.e.Listeners(tuned)) == 0:
		add("frequence", "Fréquence", diagBad, "Aucune station n'écoute tes fréquences.", "Règle ta radio sur une fréquence de l'ATC. Elles sont dans « Fréquences et radios ».", "freq")
	case !on:
		add("frequence", "Fréquence", diagOK, "Radios non lues : toutes les stations t'entendent.", "", "")
	default:
		add("frequence", "Fréquence", diagOK, "Une station t'écoute.", "", "")
	}

	// Understanding and answer.
	switch {
	case !fresh || t.heard == "":
	case t.missed:
		add("phrase", "Dernière phrase", diagWarn, "Entendue, mais pas comprise.", "Redis-la plus simplement : ton indicatif, puis ta demande. Ogma retient la correction.", "app")
		l[len(l)-1].Raw = t.heard
	case t.why != "":
	case t.answer.After(t.press):
		add("phrase", "Dernière phrase", diagOK, "Comprise, l'ATC a répondu.", "", "")
		l[len(l)-1].Raw = t.heard
	default:
		add("phrase", "Dernière phrase", diagOK, "Comprise. Certains messages, comme un collationnement, n'attendent pas de réponse.", "", "")
		l[len(l)-1].Raw = t.heard
	}

	// Sound of the answer.
	switch {
	case a.soundErr != "":
		add("son", "Son de l'ATC", diagBad, "Windows refuse la sortie audio.", "Choisis une autre sortie audio.", "mic")
	case !srs && a.cfg.Volume < 0.05:
		add("son", "Son de l'ATC", diagBad, "Le volume de l'ATC est à zéro.", "Monte le volume.", "mic")
	case now.Sub(a.missed) < time.Minute && a.missed.After(t.press):
		add("son", "Son de l'ATC", diagWarn, "L'ATC a répondu, mais tu ne pouvais pas l'entendre.", "Reviens sur sa fréquence, ou rapproche-toi : tu es peut-être hors de portée.", "freq")
	default:
		add("son", "Son de l'ATC", diagOK, "Prêt.", "", "")
	}

	d := diagnosis{State: diagOK, List: l}
	for _, s := range []string{diagBad, diagWarn} {
		for _, f := range l {
			if f.State == s && d.Main == "" {
				d.State, d.Main = s, f.ID
			}
		}
	}
	switch {
	case t.press.IsZero():
		d.Trial = "parle"
	case t.answer.After(t.press) && t.why == "" && !t.missed:
		d.Trial = "reçu"
	case t.why != "" || t.short || t.empty || t.missed:
		d.Trial = "raté"
	default:
		d.Trial = "attends"
	}
	return d
}

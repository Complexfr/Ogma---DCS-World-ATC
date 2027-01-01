package reports

import (
	"strings"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
	"ogma/internal/config"
)

// checkup is a diagnosis being made.
type checkup struct {
	a     *Reports
	t     core.Attempt // last transmission
	now   time.Time
	fresh bool // it is recent
	srs   bool // sound and microphone go through SRS
	d     diagnosis
}

func (c *checkup) add(id, name, state, text, fix, page string) {
	c.d.List = append(c.d.List, finding{ID: id, Name: name, State: state, Text: text, Fix: fix, Go: page})
}

// quote shows the phrase heard next to the last finding.
func (c *checkup) quote() { c.d.List[len(c.d.List)-1].Raw = c.t.Heard }

// voices: voices and recognition.
func (c *checkup) voices() {
	switch v := c.a.VoiceOK; {
	case v == "prête":
		c.add("voix", "Voix", diagOK, "Installées.", "", "")
	case v == "téléchargement", v == "chargement":
		c.add("voix", "Voix", diagWarn, "En cours d'installation.", "Attends la fin : Ogma ne t'entend pas encore.", "")
	case strings.HasPrefix(v, "erreur"):
		c.add("voix", "Voix", diagBad, "L'installation a échoué.", "Relance le téléchargement. Si l'erreur revient, essaie une autre connexion.", "voix")
	default:
		c.add("voix", "Voix", diagBad, "Pas installées : Ogma ne peut ni t'entendre ni parler.", "Télécharge-les, une seule fois.", "voix")
	}
}

// microphone: what brings your voice to Ogma, SRS or the microphone.
func (c *checkup) microphone() {
	a := c.a
	switch {
	case c.srs && !a.Sharing.Sh.Net.Linked():
		c.add("srs", "SRS", diagBad, "Ogma n'est pas connecté au serveur SRS.", "Connecte SRS à ton serveur, puis vérifie l'adresse sur l'accueil.", "accueil")
	case c.srs:
		c.add("srs", "SRS", diagOK, "Connecté. Ogma t'entend par SRS, pas par ton micro.", "", "")
	case a.MicErr != "" || a.Mic == nil:
		c.add("micro", "Micro", diagBad, "Aucun micro utilisable.", "Branche-le ou choisis-en un autre. Vérifie aussi que Windows autorise les applications à utiliser le micro.", "mic")
	case c.fresh && c.t.Empty && c.t.Weak:
		c.add("micro", "Micro", diagBad, "Il n'a presque rien capté.", "Coupe-t-il le son par un bouton ? Sinon, choisis un autre appareil et regarde le niveau bouger quand tu parles.", "mic")
	case c.fresh && c.t.Empty:
		c.add("micro", "Micro", diagWarn, "Du son, mais aucune parole reconnue.", "Parle plus près du micro, sans musique ni ventilateur à côté.", "mic")
	default:
		c.add("micro", "Micro", diagOK, "Prêt.", "", "")
	}
}

// talkKey: the key to talk with.
func (c *checkup) talkKey() {
	a := c.a
	keys := a.Cfg.PTT != (desktop.PTT{}) || a.Cfg.JoyPTT != (desktop.PTT{})
	if p := a.SrsProfile(); p != nil && len(p.Binds) > 0 {
		keys = true
	}
	switch {
	case !keys:
		c.add("touche", "Touche pour parler", diagBad, "Aucune.", "Choisis un bouton de joystick ou une touche du clavier.", "mic")
	case c.t.Press.IsZero():
		c.add("touche", "Touche pour parler", diagIdle, "Pas encore utilisée depuis le lancement.", "Appuie dessus, parle, puis relâche. Si rien ne change ici, choisis-la de nouveau.", "mic")
	case c.fresh && c.t.Short:
		c.add("touche", "Touche pour parler", diagWarn, "Relâchée trop vite.", "Garde-la enfoncée jusqu'au dernier mot.", "")
	default:
		c.add("touche", "Touche pour parler", diagOK, "Reconnue.", "", "")
	}
}

// dcs: the link with DCS.
func (c *checkup) dcs() {
	a := c.a
	color, text, help := a.Rights.DcsState()
	s, page := diagOK, ""
	if color == "orange" {
		s = diagWarn
	} else if color == "rouge" {
		s = diagBad
	}
	if !a.Hooked && s != diagOK {
		page = "liaison"
	}
	c.add("dcs", "DCS", s, text+".", help, page)
}

// frequency: the radios, and who listens to them.
func (c *checkup) frequency() {
	a := c.a
	tuned, on := a.Tuned()
	switch {
	case c.srs:
	case c.fresh && c.t.Why != "":
		c.add("frequence", "Fréquence", diagBad, "Non reçu : "+c.t.Why, "Règle ta radio sur une fréquence de l'ATC. Elles sont dans « Fréquences et radios ».", "freq")
	case on && len(tuned) == 0:
		c.add("frequence", "Fréquence", diagBad, "Radio du cockpit éteinte.", "Allume-la et règle une fréquence de l'ATC.", "freq")
	case on && len(a.E.Listeners(tuned)) == 0:
		c.add("frequence", "Fréquence", diagBad, "Aucune station n'écoute tes fréquences.", "Règle ta radio sur une fréquence de l'ATC. Elles sont dans « Fréquences et radios ».", "freq")
	case !on:
		c.add("frequence", "Fréquence", diagOK, "Radios non lues : toutes les stations t'entendent.", "", "")
	default:
		c.add("frequence", "Fréquence", diagOK, "Une station t'écoute.", "", "")
	}
}

// phrase: understanding and answer.
func (c *checkup) phrase() {
	switch {
	case !c.fresh || c.t.Heard == "":
	case c.t.Missed:
		c.add("phrase", "Dernière phrase", diagWarn, "Entendue, mais pas comprise.", "Redis-la plus simplement : ton indicatif, puis ta demande. Ogma retient la correction.", "app")
		c.quote()
	case c.t.Why != "":
	case c.t.Answer.After(c.t.Press):
		c.add("phrase", "Dernière phrase", diagOK, "Comprise, l'ATC a répondu.", "", "")
		c.quote()
	default:
		c.add("phrase", "Dernière phrase", diagOK, "Comprise. Certains messages, comme un collationnement, n'attendent pas de réponse.", "", "")
		c.quote()
	}
}

// sound: sound of the answer.
func (c *checkup) sound() {
	a := c.a
	switch {
	case a.Voices.SoundErr != "":
		c.add("son", "Son de l'ATC", diagBad, "Windows refuse la sortie audio.", "Choisis une autre sortie audio.", "mic")
	case !c.srs && a.Cfg.Volume < 0.05:
		c.add("son", "Son de l'ATC", diagBad, "Le volume de l'ATC est à zéro.", "Monte le volume.", "mic")
	case c.now.Sub(a.Missed) < config.Reports.MissedFresh && a.Missed.After(c.t.Press):
		c.add("son", "Son de l'ATC", diagWarn, "L'ATC a répondu, mais tu ne pouvais pas l'entendre.", "Reviens sur sa fréquence, ou rapproche-toi : tu es peut-être hors de portée.", "freq")
	default:
		c.add("son", "Son de l'ATC", diagOK, "Prêt.", "", "")
	}
}

// mainCause picks the first failure, otherwise the first warning.
func (c *checkup) mainCause() {
	for _, s := range []string{diagBad, diagWarn} {
		for _, f := range c.d.List {
			if f.State == s && c.d.Main == "" {
				c.d.State, c.d.Main = s, f.ID
			}
		}
	}
}

// trial is the step of the assistant's radio check.
func (c *checkup) trial() string {
	switch {
	case c.t.Press.IsZero():
		return "parle"
	case c.t.Answer.After(c.t.Press) && c.t.Why == "" && !c.t.Missed:
		return "reçu"
	case c.t.Why != "" || c.t.Short || c.t.Empty || c.t.Missed:
		return "raté"
	}
	return "attends"
}

package news

import "strings"

// Phrase is one CVSS metric translated into plain language.
type Phrase struct {
	Metric string            `json:"metric"`
	Level  string            `json:"level"` // bad | warn | ok — how much it favours the attacker
	Text   map[string]string `json:"text"`
}

type metricDef struct {
	name   map[string]string
	values map[string]valueDef
}

type valueDef struct {
	level string
	it    string
	en    string
}

var cvssMetrics = map[string]metricDef{
	"AV": {map[string]string{"it": "Vettore di attacco", "en": "Attack vector"}, map[string]valueDef{
		"N": {"bad", "sfruttabile da remoto via rete (anche da internet)", "exploitable remotely over the network (even from the internet)"},
		"A": {"warn", "l'attaccante deve stare sulla stessa rete locale (LAN, Wi-Fi, Bluetooth)", "attacker must be on the same local network (LAN, Wi-Fi, Bluetooth)"},
		"L": {"ok", "serve un accesso locale al sistema (shell o file aperto dall'utente)", "requires local access to the system (shell or a file the user opens)"},
		"P": {"ok", "serve accesso fisico al dispositivo", "requires physical access to the device"},
	}},
	"AC": {map[string]string{"it": "Complessità", "en": "Complexity"}, map[string]valueDef{
		"L": {"bad", "bassa: l'attacco funziona in modo affidabile, senza condizioni particolari", "low: the attack works reliably with no special conditions"},
		"H": {"ok", "alta: servono condizioni particolari (race condition, configurazione specifica, info segrete)", "high: special conditions are required (race condition, specific config, secret info)"},
	}},
	"AT": {map[string]string{"it": "Requisiti di attacco", "en": "Attack requirements"}, map[string]valueDef{
		"N": {"bad", "nessun requisito sul sistema bersaglio", "no requirements on the target deployment"},
		"P": {"ok", "il bersaglio deve trovarsi in uno stato o configurazione particolare", "the target must be in a particular state or configuration"},
	}},
	"PR": {map[string]string{"it": "Privilegi richiesti", "en": "Privileges required"}, map[string]valueDef{
		"N": {"bad", "nessuno: non serve alcun account", "none: no account needed"},
		"L": {"warn", "bassi: basta un account utente normale", "low: a regular user account is enough"},
		"H": {"ok", "alti: serve un account amministratore", "high: an administrator account is required"},
	}},
	"UI": {map[string]string{"it": "Interazione utente", "en": "User interaction"}, map[string]valueDef{
		"N": {"bad", "nessuna: la vittima non deve fare nulla", "none: the victim does not need to do anything"},
		"R": {"warn", "la vittima deve compiere un'azione (aprire un link o un file)", "the victim must take an action (open a link or a file)"},
		"P": {"warn", "la vittima deve compiere un'azione semplice (es. visitare una pagina)", "passive: the victim must take a simple action (e.g. visit a page)"},
		"A": {"ok", "la vittima deve compiere azioni attive e consapevoli", "active: the victim must take deliberate, conscious steps"},
	}},
	"S": {map[string]string{"it": "Portata", "en": "Scope"}, map[string]valueDef{
		"U": {"ok", "l'impatto resta nel componente vulnerabile", "impact stays within the vulnerable component"},
		"C": {"bad", "l'impatto si estende ad altri componenti (es. evasione dalla sandbox o dalla VM)", "impact spreads to other components (e.g. sandbox or VM escape)"},
	}},
	"C":  impact("Riservatezza", "Confidentiality", "lettura di tutti i dati", "full read access to data", "lettura di parte dei dati", "partial data disclosure"),
	"I":  impact("Integrità", "Integrity", "modifica totale dei dati o del codice", "full tampering with data or code", "modifica di parte dei dati", "partial data tampering"),
	"A":  impact("Disponibilità", "Availability", "blocco totale del servizio", "full service outage", "rallentamenti o blocchi parziali", "degraded or partial outage"),
	"VC": impact("Riservatezza (sistema vulnerabile)", "Confidentiality (vulnerable system)", "lettura di tutti i dati", "full read access to data", "lettura di parte dei dati", "partial data disclosure"),
	"VI": impact("Integrità (sistema vulnerabile)", "Integrity (vulnerable system)", "modifica totale dei dati o del codice", "full tampering with data or code", "modifica di parte dei dati", "partial data tampering"),
	"VA": impact("Disponibilità (sistema vulnerabile)", "Availability (vulnerable system)", "blocco totale del servizio", "full service outage", "rallentamenti o blocchi parziali", "degraded or partial outage"),
	"SC": impact("Riservatezza (altri sistemi)", "Confidentiality (other systems)", "lettura di tutti i dati di sistemi collegati", "full data disclosure on connected systems", "lettura parziale su sistemi collegati", "partial disclosure on connected systems"),
	"SI": impact("Integrità (altri sistemi)", "Integrity (other systems)", "modifica totale di sistemi collegati", "full tampering of connected systems", "modifica parziale di sistemi collegati", "partial tampering of connected systems"),
	"SA": impact("Disponibilità (altri sistemi)", "Availability (other systems)", "blocco totale di sistemi collegati", "full outage of connected systems", "blocco parziale di sistemi collegati", "partial outage of connected systems"),
	// CVSS v2
	"Au": {map[string]string{"it": "Autenticazione", "en": "Authentication"}, map[string]valueDef{
		"N": {"bad", "nessuna autenticazione richiesta", "no authentication required"},
		"S": {"warn", "basta autenticarsi una volta", "a single authentication is required"},
		"M": {"ok", "servono più autenticazioni", "multiple authentications are required"},
	}},
}

func impact(it, en, hiIT, hiEN, loIT, loEN string) metricDef {
	return metricDef{map[string]string{"it": it, "en": en}, map[string]valueDef{
		"H": {"bad", "alto: " + hiIT, "high: " + hiEN},
		"C": {"bad", "completo: " + hiIT, "complete: " + hiEN}, // v2
		"L": {"warn", "basso: " + loIT, "low: " + loEN},
		"P": {"warn", "parziale: " + loIT, "partial: " + loEN}, // v2
		"N": {"ok", "nessuno", "none"},
	}}
}

// v2 uses different letters for AV/AC
var v2Remap = map[string]map[string]string{
	"AV": {"N": "N", "A": "A", "L": "L"},
	"AC": {"L": "L", "M": "L", "H": "H"},
}

var metricOrder = []string{"AV", "AC", "AT", "PR", "Au", "UI", "S", "C", "I", "A", "VC", "VI", "VA", "SC", "SI", "SA"}

// ExplainVector turns "CVSS:3.1/AV:N/AC:L/..." into plain-language phrases (it + en).
func ExplainVector(vector string) []Phrase {
	if vector == "" {
		return nil
	}
	isV2 := !strings.HasPrefix(vector, "CVSS:")
	vals := map[string]string{}
	for _, part := range strings.Split(vector, "/") {
		kv := strings.SplitN(part, ":", 2)
		if len(kv) == 2 && kv[0] != "CVSS" {
			vals[kv[0]] = kv[1]
		}
	}
	var out []Phrase
	for _, k := range metricOrder {
		v, ok := vals[k]
		if !ok {
			continue
		}
		if isV2 {
			if r, ok := v2Remap[k]; ok {
				v = r[v]
			}
		}
		def, ok := cvssMetrics[k]
		if !ok {
			continue
		}
		vd, ok := def.values[v]
		if !ok {
			continue
		}
		out = append(out, Phrase{
			Metric: k, Level: vd.level,
			Text: map[string]string{
				"it": def.name["it"] + ": " + vd.it,
				"en": def.name["en"] + ": " + vd.en,
			},
		})
	}
	return out
}

// SeverityFromScore maps a CVSS base score to the standard qualitative rating.
func SeverityFromScore(s float64) string {
	switch {
	case s >= 9.0:
		return "CRITICAL"
	case s >= 7.0:
		return "HIGH"
	case s >= 4.0:
		return "MEDIUM"
	case s > 0:
		return "LOW"
	}
	return ""
}

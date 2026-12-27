<p align="center"><img src="docs/images/logo.svg" width="80" height="80" alt=""></p>

<h1 align="center">Cyber Academy</h1>

<p align="center">
  Un'accademia di cybersecurity gratuita che gira sul tuo computer, nel browser.<br>
  56 lab pratici, esercizi per le certificazioni e notizie sulle vulnerabilità, in italiano e in inglese.
</p>

<p align="center">
  <a href="https://github.com/ejhstr/cyber-academy/actions/workflows/ci.yml"><img src="https://github.com/ejhstr/cyber-academy/actions/workflows/ci.yml/badge.svg" alt="Test"></a>
  <a href="https://github.com/ejhstr/cyber-academy/releases/latest"><img src="https://img.shields.io/github/v/release/ejhstr/cyber-academy?label=versione&color=00854a" alt="Ultima versione"></a>
  <a href="#licenza"><img src="https://img.shields.io/badge/licenza-MIT%20%2B%20CC%20BY--SA%204.0-1f6fc5" alt="Licenza: MIT e CC BY-SA 4.0"></a>
</p>

<p align="center">
  <a href="#installazione">Installazione</a> ·
  <a href="#cosa-contiene">Cosa contiene</a> ·
  <a href="#sicurezza">Sicurezza</a> ·
  <a href="docs/manual.md">Manuale</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <img src="docs/images/it/lab.gif" width="820" alt="Il primo lab: si avvia, si analizza il server con nmap dal terminale nel browser e si risponde a due domande.">
</p>

Ogni lab è una piccola rete di macchine che girano in Docker: un negozio online con una SQL
injection, un server in cui è entrato qualcuno, il dominio di un'azienda da esplorare. Ci lavori da un
terminale Kali nel browser, rispondi alle domande e raccogli le flag. Non devi creare un account né
pagare niente, e basta un vecchio portatile con 4 GB di memoria.

> [!NOTE]
> Il codice, i lab, le lezioni e le domande li ha scritti un'IA, e nessun esperto certificato li ha
> rivisti. Vedi [come è nata](#come-è-nata).

> [!WARNING]
> Usa quello che impari solo su questi lab, o su sistemi per cui hai un'autorizzazione.

## Installazione

| Cosa serve | |
|---|---|
| Computer | Un PC a 64 bit (x86-64) con Linux, in una versione uscita dal 2022 in poi |
| Memoria | 4 GB, con circa 1 GB libero mentre un lab è acceso |
| Disco | Circa 6 GB per il primo lab, 10 GB se li apri tutti |
| Programmi | Docker 20.10 o più recente |

Provata su Ubuntu 22.04 e 24.04, Debian 12 e 13 e Kali. Su Windows o macOS serve una macchina virtuale
con Linux; WSL 2 non è stato provato.

**1. Installa Docker**, se non ce l'hai. Su Ubuntu, Linux Mint, Kali e Debian 13:

```bash
sudo apt update
sudo apt install docker.io docker-buildx
sudo usermod -aG docker $USER
```

Su Debian 12 togli `docker-buildx`: quel pacchetto non c'è e non serve. Per gli altri sistemi segui la
[guida di Docker](https://docs.docker.com/engine/install/), poi esegui l'ultimo comando.

**2. Scarica l'accademia e installala:**

```bash
wget https://github.com/ejhstr/cyber-academy/releases/latest/download/cyber-academy-linux-x86_64.tar.gz
tar xzf cyber-academy-linux-x86_64.tar.gz
./cyber-academy/deploy/install.sh
```

Per l'installazione non serve `sudo`: crea un piccolo servizio per il tuo utente e ti avvisa se manca
qualcosa.

**3. Apri <http://localhost:8787>** e avvia il primo lab, *Orientamento: primo contatto*. Il primo avvio
richiede da 10 a 20 minuti, perché costruisce la macchina Kali da cui lavori. Succede una volta sola: poi
bastano pochi secondi, o qualche minuto per un lab che non hai mai aperto.

Per usarla dal telefono c'è la guida a [Tailscale](docs/tailscale.md). Aggiornamenti, copie di sicurezza,
impostazioni e disinstallazione sono nel [manuale](docs/manual.md). Entrambi sono in inglese.

<details>
<summary><b>Compilarla dal codice sorgente</b></summary>
<br>

Oltre a Docker servono Go 1.26 o più recente, Node 20.19 o più recente e un compilatore C (`gcc`).
`make check` ti dice quale manca.

```bash
git clone https://github.com/ejhstr/cyber-academy.git
cd cyber-academy
make install
```

</details>

## Cosa contiene

### 56 lab su 9 linee

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/it/lines-dark.png">
  <img src="docs/images/it/lines-light.png" alt="Il corso come una mappa della metropolitana: test di ingresso, 9 lab di fondamenti, poi sei linee (web, privilege escalation Linux, Active Directory, blue team, red team, binary exploitation) che si riuniscono all'esame Elite.">
</picture>

Ogni pallino è un lab. Il test di ingresso (54 domande e una prova pratica) ti dice da dove partire e
segna come superato quello che sai già. Dopo i fondamenti scegli la tua linea. L'ultima fermata è il
pentest completo di un'azienda inventata, con un report da scrivere.

<details>
<summary><b>Gli argomenti di ogni linea</b></summary>
<br>

| Linea | Lab | Da | A |
|---|---|---|---|
| **Fondamenti** | primo contatto, shell e permessi, ricognizione di rete, enumerazione dei servizi, basi del web, password e hash, codifiche a strati, dati nascosti nei file, esame finale | base | facile |
| **Web Pentest** | SQL injection, IDOR, CORS, command injection, SSRF, upload di file, SSTI, stored XSS, inclusione di file, XXE, JWT, deserializzazione insicura, e tre falle prese dalle notizie (GeoServer, un bridge MCP, il dev server di Vite) | facile | difficile |
| **Privilege Escalation Linux** | sudo e capability, cron, PATH, GTFOBins, LD_PRELOAD, wildcard con tar, `/etc/passwd` scrivibile, capability dei file | facile | medio |
| **Active Directory** (simulato con Samba) | primo accesso, password spraying, segreti nelle condivisioni SMB, movimento laterale, esame finale | medio | esperto |
| **Blue Team** | audit di hardening, triage di phishing, brute force SSH, un server compromesso, caccia alla minaccia, un incidente su Drupal, analisi dell'access log | facile | medio |
| **Operazioni Red Team** | enumerazione e primo accesso, password spraying, una chiave SSH esposta, pivoting tra due reti, dalla ricognizione all'esecuzione di codice | facile | medio |
| **Binary Exploitation** | stack overflow, sovrascrittura di una variabile, format string, integer overflow, ROP | facile | difficile |
| **Esame Elite** | un'intera azienda, dall'esterno fino al database di produzione | esperto | esperto |

</details>

Si usa un lab alla volta. Va in pausa da solo dopo un'ora senza attività e conserva il tuo lavoro, e puoi
riavviarlo da zero quando vuoi. Gli aiuti costano punti. Se ti arrendi, ricevi la soluzione completa.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/it/lab-dark.png">
  <img src="docs/images/it/lab-light.png" alt="Un lab del blue team: la linea con le sue sette fermate, la difficoltà, la lezione e le flag da trovare.">
</picture>

In sette lab stai dalla parte di chi difende. In questo ricevi l'access log di un server web che è stato
attaccato, e scopri chi è stato, come ha fatto e che cosa ha preso.

### Lezioni brevi per il telefono

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/phones-dark.png">
  <img src="docs/images/phones-light.png" alt="Tre schermate del telefono: una carta sulla SQL injection, la mappa con 110 concetti su 254 sbloccati e il terminale di un lab.">
</picture>

I 50 mazzi Flash spiegano un argomento ciascuno in poche carte, con un breve test alla fine. Un mazzo
completato accende i suoi concetti su una mappa, così vedi che cosa sai e a che cosa si collega. Anche il
terminale dei lab funziona sul telefono.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/it/map-dark.png">
  <img src="docs/images/it/map-light.png" alt="La mappa concettuale dell'area web, con i concetti imparati accesi in verde e gli altri bloccati.">
</picture>

### Esercizi per le certificazioni

<img src="docs/images/exam.png" alt="Una domanda di Security+ sulla MFA fatigue con una risposta sbagliata: si vedono l'opzione giusta, il motivo e l'obiettivo d'esame.">

Le 1.274 domande originali seguono gli obiettivi pubblici di cinque esami: CompTIA Security+ (272), CySA+
(255) e PenTest+ (270), ISC2 CC (300) ed eJPT (177, a cui si risponde lavorando sui lab dell'accademia).
Puoi esercitarti su un argomento alla volta, con una spiegazione dopo ogni risposta, oppure fare una
simulazione a tempo che finisce con un resoconto per ogni dominio. Nessuna domanda è copiata da un esame
vero. Questa parte è solo in inglese, come gli esami.

### Notizie sulle vulnerabilità

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/it/cve-dark.png">
  <img src="docs/images/it/cve-light.png" alt="Una vulnerabilità di Drupal: sfruttata attivamente, con un exploit pubblico e una correzione disponibile, la spiegazione del difetto in parole semplici e un lab collegato.">
</picture>

Ogni sei ore arrivano le nuove CVE. Per ognuna leggi in parole semplici che difetto è, come si previene,
se qualcuno la sta già sfruttando e se c'è una correzione. Quando l'accademia ha un lab sullo stesso tipo
di difetto, trovi il collegamento.

Ci sono anche 9 guide più lunghe, per esempio su nmap, sulla ricognizione web e su come si scrive un report.

## Sicurezza

- I lab stanno su reti Docker chiuse: non raggiungono internet, il tuo computer o la rete di casa.
- L'accademia risponde solo sul tuo computer, a meno che tu non attivi Tailscale per gli altri tuoi dispositivi.
- Non ci sono account né tracciamento. Va su internet per scaricare le notizie e per costruire i lab.
- Per avviare i lab usa il gruppo `docker`, che ha gli stessi poteri di root. Tieni aggiornati Docker e il sistema.

[SECURITY.md](SECURITY.md) spiega nel dettaglio, in inglese, che cosa è protetto e che cosa no.

## Come è nata

Il codice, i lab, le lezioni e le domande li ha scritti un'IA, [Claude Code](https://claude.com/claude-code),
diretta da una persona. [AI-DECLARATION.md](AI-DECLARATION.md) dice, in inglese, chi ha fatto che cosa.

- A ogni modifica partono dei test automatici. Una volta a settimana GitHub costruisce e avvia tutti i lab e controlla che le flag siano al loro posto.
- I lab sono stati provati risolvendoli.
- Nessun esperto certificato ha rivisto le lezioni e le domande. Se una non è d'accordo con una fonte ufficiale, fidati della fonte e [segnala l'errore](https://github.com/ejhstr/cyber-academy/issues/new/choose), anche in italiano.

## Documentazione

I documenti sono in inglese, l'avviso legale è in entrambe le lingue.

- [Manuale](docs/manual.md): comandi di tutti i giorni, aggiornamenti, copie di sicurezza, impostazioni, problemi, disinstallazione
- [Tailscale](docs/tailscale.md): aprire l'accademia dal telefono o da un altro computer
- [Contribuire](CONTRIBUTING.md): test, come si scrive un lab, com'è organizzato il progetto
- [Sicurezza](SECURITY.md) e [avviso legale](LEGAL.md)

## Licenza

- Codice: [MIT](LICENSE)
- Lezioni, lab e domande (`content/`): [CC BY-SA 4.0](content/LICENSE.md)
- Programmi e caratteri inclusi: [THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt)

Il progetto non è affiliato a CompTIA, INE, ISC2 o altri enti di certificazione, né sponsorizzato o
approvato da loro. Usa l'API dell'NVD, ma non è approvato né certificato dall'NVD.

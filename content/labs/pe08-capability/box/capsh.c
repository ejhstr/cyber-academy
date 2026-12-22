/*
 * capsh - piccolo helper "amministrativo" (Ditta Morandi).
 *
 * I tecnici lo usano per lanciare un paio di comandi di manutenzione che
 * "devono girare come root". Invece di installarlo SUID, qualcuno ha pensato
 * di essere piu' moderno e gli ha dato una FILE CAPABILITY con setcap:
 *
 *     setcap cap_setuid+ep /opt/capsh
 *
 * Risultato (BUG DIDATTICO, CWE-250 Execution with Unnecessary Privileges /
 * CWE-732 Incorrect Permission Assignment): il programma NON e' SUID, ma porta
 * nei suoi insiemi "effective" e "permitted" la capability CAP_SETUID. Quando
 * un utente qualunque lo esegue, il processo puo' chiamare setuid(0) e
 * diventare root a tutti gli effetti, poi lancia una shell. E' pericoloso
 * esattamente come un binario SUID root: regala una shell di root a chiunque
 * possa eseguire il file.
 *
 * Nota: non essendo SUID, `ls -l` non mostra la 's'. Si scopre solo con
 * `getcap` (o leggendo gli attributi estesi security.capability).
 */
#include <stdio.h>
#include <sys/types.h>
#include <unistd.h>

int main(int argc, char **argv) {
    (void)argc;
    (void)argv;

    /* la capability cap_setuid e' "effective": la chiamata va a buon fine
       anche partendo da un utente non privilegiato. */
    setgid(0);
    setuid(0);

    /* avvia una shell con i privilegi appena ottenuti. Senza argomenti /bin/sh
       legge i comandi da stdin: percio' si puo' pilotare anche via pipe
       (verifica non interattiva), p.es.  printf 'id\n' | /opt/capsh */
    execl("/bin/sh", "sh", (char *)NULL);

    /* raggiunto solo se execl fallisce */
    perror("capsh: execl");
    return 1;
}

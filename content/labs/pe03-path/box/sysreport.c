/*
 * sysreport - piccolo strumento di diagnostica di sistema (Ditta Morandi).
 *
 * Raccoglie qualche informazione sull'host e la archivia in /tmp/sysreport.tgz.
 * Viene installato SUID root (-rwsr-xr-x root:root) perche' "deve leggere file
 * di sistema" - cosi' l'avevano motivato i tecnici.
 *
 * BUG DIDATTICO (CWE-426 Untrusted Search Path / CWE-427 Uncontrolled Search
 * Path Element): il comando esterno e' richiamato PER NOME ("tar"), senza
 * percorso assoluto. system() lo esegue tramite /bin/sh, che lo cerca nelle
 * cartelle di $PATH, una variabile che l'utente che lancia il programma
 * controlla. Il programma NON reimposta $PATH e NON usa un percorso assoluto:
 * chi controlla il PATH controlla cosa gira qui dentro... come root.
 */
#include <stdio.h>
#include <stdlib.h>
#include <sys/types.h>
#include <unistd.h>

int main(void) {
    puts("sysreport :: strumento diagnostico Ditta Morandi");
    puts("Raccolta dello stato del sistema in corso...");

    /* "il tool deve leggere file di sistema", quindi si alza a root pieno
       (CWE-250, privilegi non necessari). Effetto collaterale: il comando
       esterno qui sotto girera' con uid reale 0, percio' /bin/sh (dash) non
       rinuncia ai privilegi e il PATH hijack arriva fino a root. */
    setgid(0);
    setuid(0);

    /* <-- la riga vulnerabile: "tar" per nome, nessun percorso assoluto,
           nessuna sanificazione di PATH. system() consulta $PATH. */
    int rc = system("tar -czf /tmp/sysreport.tgz /etc/hostname /etc/os-release 2>/dev/null");

    puts("sysreport :: archivio salvato in /tmp/sysreport.tgz");
    return rc;
}

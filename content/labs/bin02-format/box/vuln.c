/*
 * vuln - programma didattico per imparare la format string non controllata
 *        (CWE-134 Use of Externally-Controlled Format String).
 *
 * All'avvio, girando come root grazie al bit SUID, il programma apre e legge
 * /root/root.txt dentro un buffer di stack LOCALE (secret[64]) con I/O di file
 * GREZZO (open/read, niente shell). La flag di root finisce quindi nella memoria
 * del processo ma NON viene mai stampata.
 *
 * Poi legge UNA riga di input dall'utente (con fgets, quindi la lettura e'
 * limitata: l'input in se' non e' il bug) e la passa a printf COME STRINGA DI
 * FORMATO:
 *
 *     printf(buf);            <-- LA RIGA VULNERABILE
 *
 * invece del corretto  printf("%s", buf);  oppure  fputs(buf, stdout);
 *
 * Cosi' le conversioni che l'utente mette nell'input (%p, %x, %lx, %s, %n...)
 * vengono interpretate da printf, che va a leggere argomenti che NON esistono:
 * li pesca dai registri e poi DALLO STACK. Una sequenza di %p (o %lx) "cammina"
 * sullo stack e stampa parola per parola la memoria del frame, dove vivono anche
 * i byte di secret[]: la flag di root trapela in esadecimale, in little-endian.
 *
 * BUG DIDATTICO: compilato con  gcc -fno-stack-protector  (e -no-pie). Il leak
 * NON ha bisogno di indirizzi fissi: legge byte di stack a prescindere. Qui
 * -no-pie serve solo a rendere l'eventuale analisi con objdump/gdb piu' semplice
 * per chi inizia; il difetto e' il format string, non la posizione del codice.
 *
 * L'utente NON puo' leggere /root/root.txt direttamente (root:root 0600):
 * l'UNICA via per recuperarla e' il leak via format string dal processo SUID.
 */
#include <stdio.h>
#include <unistd.h>
#include <fcntl.h>

int main(void) {
    char secret[64];     /* la flag di root viene letta qui: resta sullo stack */
    char buf[256];       /* la riga di input dell'utente (lettura LIMITATA) */

    setvbuf(stdout, NULL, _IONBF, 0);

    /* Giriamo come root (euid=0, bit SUID): apriamo e leggiamo la flag di root
       con I/O di file grezzo. La flag entra nella memoria del processo ma non
       viene stampata: la "custodiamo" soltanto. */
    for (size_t i = 0; i < sizeof(secret); i++) secret[i] = 0;
    int fd = open("/root/root.txt", O_RDONLY);
    if (fd >= 0) {
        ssize_t n = read(fd, secret, sizeof(secret) - 1);
        if (n > 0) {
            /* togliamo un eventuale newline finale, per pulizia */
            if (secret[n - 1] == '\n') secret[n - 1] = '\0';
        }
        close(fd);
    }

    puts("== programma didattico: format string non controllata ==");
    puts("vuln :: scrivi un messaggio e te lo ristampo:");

    /* lettura dell'input LIMITATA: l'input in se' non e' il problema. */
    if (!fgets(buf, sizeof(buf), stdin))
        return 0;

    /* <-- LA RIGA VULNERABILE: l'input dell'utente e' usato COME formato.
           Corretto sarebbe:  printf("%s", buf);  oppure  fputs(buf, stdout);
           Cosi' invece %p/%x/%lx/%s "camminano" sullo stack e fanno trapelare
           i byte di secret[] (la flag di root). */
    printf(buf);

    /* Nota: secret[] viene "usato" qui sotto solo perche' il compilatore non lo
       elimini come variabile morta; il valore non viene comunque stampato. */
    if (secret[0] == 1) puts(secret);   /* ramo mai preso (secret[0] e' 0 o ASCII) */

    return 0;
}

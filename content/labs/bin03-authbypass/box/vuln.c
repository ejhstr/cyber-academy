/*
 * vuln - programma didattico per imparare l'overflow di una variabile ADIACENTE.
 *
 * NON e' un dirottamento dell'indirizzo di ritorno (quello e' bin01): qui
 * l'overflow di un buffer sovrascrive una VARIABILE LOCALE vicina in memoria,
 * cioe' il flag di autorizzazione. E' il caso piu' semplice di overflow e serve
 * a capire come sono disposte le variabili sullo stack.
 *
 * Nel frame di check() c'e' una struct con, nell'ordine:
 *     char name[32];            // il buffer riempito con l'input dell'utente
 *     volatile int authorized;  // la decisione di sicurezza, SUBITO DOPO name
 * I membri di una struct stanno in memoria nell'ordine di dichiarazione, quindi
 * 'authorized' sta esattamente all'offset 32, attaccato alla fine di name[32].
 *
 * La lettura NON e' limitata: read(0, s.name, 128) scrive fino a 128 byte in un
 * buffer da 32 -> i byte in eccesso traboccano in 'authorized'
 * (CWE-787 Out-of-bounds Write / CWE-121 Stack-based Buffer Overflow).
 * Con un input normale e corto 'authorized' resta 0 e l'accesso e' negato;
 * scrivendo oltre i 32 byte si mette 'authorized' a un valore != 0 e il
 * programma, girando come root (bit SUID), apre e stampa /root/root.txt.
 *
 * BUG DIDATTICO: compilato di proposito SENZA lo stack protector
 *   gcc -fno-stack-protector
 * Il canary (-fstack-protector-strong) NON fermerebbe questo caso particolare
 * (l'overflow resta dentro il frame, prima del canary), ma FORTIFY_SOURCE e un
 * input limitato si': vedi la soluzione per i rimedi. 'volatile' impedisce al
 * compilatore di ottimizzare via la variabile e la sua verifica.
 *
 * check() legge /root/root.txt con I/O di file GREZZO (open/read/write), NON con
 * system()/una shell: cosi' l'euid=root del bit SUID basta a leggere una flag di
 * soli root, senza incappare nel drop di privilegi di dash su Debian.
 *
 * --- english ---
 * Teaching program for an ADJACENT-variable overflow (NOT a return-address
 * hijack, which is bin01). Overflowing name[32] writes into the neighbouring
 * local 'authorized' (offset 32, guaranteed by struct member order). A normal
 * short input leaves authorized==0 (access denied); writing past 32 bytes sets
 * authorized!=0 and the program, running as root via the SUID bit, prints
 * /root/root.txt. Compiled -fno-stack-protector on purpose; see the solution
 * for the fixes (bounded input, FORTIFY, don't keep auth state next to a buffer).
 */
#include <stdio.h>
#include <unistd.h>
#include <fcntl.h>

/* Gira come root (bit SUID): apre e stampa la flag di root su stdout. */
static void stampa_flag_root(void) {
    char flag[128];
    int fd = open("/root/root.txt", O_RDONLY);
    if (fd < 0) {
        static const char err[] = "errore: impossibile aprire /root/root.txt\n";
        write(2, err, sizeof(err) - 1);
        _exit(1);
    }
    ssize_t n = read(fd, flag, sizeof(flag));
    if (n > 0)
        write(1, flag, (size_t)n);   /* flag di root -> stdout */
    close(fd);
}

void check(void) {
    struct session {
        char name[32];              /* buffer riempito dall'utente */
        volatile int authorized;    /* decisione di sicurezza, adiacente a name */
    } s;
    s.authorized = 0;               /* di default: NON autorizzato */

    puts("vuln :: come ti chiami? (l'input non ha limiti di lunghezza)");
    /* <-- la riga vulnerabile: 128 byte letti in un buffer da 32 -> overflow
           dei byte in eccesso dentro s.authorized (offset 32). */
    read(0, s.name, 128);

    if (s.authorized != 0) {
        puts("vuln :: autorizzato. ecco la flag:");
        stampa_flag_root();         /* euid=root grazie al bit SUID */
    } else {
        puts("accesso negato");
    }
    _exit(0);   /* esce pulito: non torna su un frame potenzialmente corrotto */
}

int main(void) {
    setvbuf(stdout, NULL, _IONBF, 0);
    puts("== programma didattico: overflow di variabile adiacente ==");
    check();
    return 0;
}

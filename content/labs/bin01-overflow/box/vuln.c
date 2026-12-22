/*
 * vuln - programma didattico per imparare lo stack buffer overflow (ret2win).
 *
 * Legge dell'input in un buffer di stack piccolo e di dimensione fissa con una
 * lettura NON limitata: read(0, buf, 512) scrive fino a 512 byte in un buffer
 * da 64 -> overflow dello stack (CWE-121 Stack-based Buffer Overflow /
 * CWE-787 Out-of-bounds Write).
 *
 * Esiste una funzione win() che NON viene mai richiamata sul percorso normale.
 * Sovrascrivendo l'indirizzo di ritorno salvato di vuln() con l'indirizzo di
 * win(), l'esecuzione viene dirottata su win() ("ret2win").
 *
 * BUG DIDATTICO: compilato di proposito SENZA protezioni moderne
 *   gcc -fno-stack-protector -no-pie
 * cioe' niente stack canary (l'overflow non viene rilevato) e niente PIE
 * (indirizzi FISSI: win() sta sempre allo stesso posto). Cosi' l'esercizio e'
 * deterministico e adatto a chi inizia. NX puo' restare attivo: ret2win non
 * esegue shellcode, riusa solo codice gia' presente nel binario.
 *
 * win() legge /root/root.txt con I/O di file GREZZO (open/read/write), NON con
 * system()/una shell: cosi' l'euid=root del bit SUID basta a leggere una flag
 * di soli root, senza incappare nel drop di privilegi di dash su Debian
 * (dash, se euid!=ruid, abbassa i privilegi: una shell non servirebbe a nulla).
 */
#include <stdio.h>
#include <unistd.h>
#include <fcntl.h>

/* NON richiamata sul percorso normale: e' il bersaglio del ret2win.
   Gira come root (bit SUID) e stampa la flag di root su stdout. */
void win(void) {
    char flag[128];
    int fd = open("/root/root.txt", O_RDONLY);
    if (fd < 0) {
        static const char err[] = "win(): impossibile aprire /root/root.txt\n";
        write(2, err, sizeof(err) - 1);
        _exit(1);
    }
    ssize_t n = read(fd, flag, sizeof(flag));
    if (n > 0)
        write(1, flag, (size_t)n);   /* flag di root -> stdout */
    close(fd);
    _exit(0);                         /* esce pulito: niente ritorno sul frame corrotto */
}

void vuln(void) {
    char buf[64];
    puts("vuln :: inserisci i dati (l'input non ha limiti di lunghezza)");
    /* <-- la riga vulnerabile: 512 byte letti in un buffer da 64 -> overflow */
    read(0, buf, 512);
    puts("vuln :: dati ricevuti.");
}

int main(void) {
    setvbuf(stdout, NULL, _IONBF, 0);
    puts("== programma didattico: stack overflow (ret2win) ==");
    vuln();
    puts("ritorno normale: win() non e' stato richiamato.");
    return 0;
}

/*
 * vuln - programma didattico: un difetto di INTERO CON SEGNO aggira un controllo
 *        di dimensione e apre la strada a uno stack overflow -> ret2win
 *        (CWE-190 Integer Overflow or Wraparound + CWE-121 Stack-based Buffer
 *        Overflow).
 *
 * Il programma legge una LUNGHEZZA n e poi legge n byte in un buffer di stack da
 * 64. Prima della lettura c'e' un controllo di dimensione:
 *
 *     short n; read(0, &n, sizeof(n));   // n e' un intero CON SEGNO a 16 bit
 *     if (n <= 64) read(0, buf, (unsigned short)n);   // <-- il bug
 *
 * Il controllo "n <= 64" sembra sicuro ("accetto solo lunghezze che stanno nei
 * 64 byte di buf"), ma n e' CON SEGNO mentre il terzo argomento di read() e'
 * size_t (SENZA segno). Un valore NEGATIVO (es. -1) PASSA il controllo "<= 64"
 * perche' -1 <= 64 e' vero; poi, usato come dimensione SENZA segno, lo stesso -1
 * NON e' piccolo: i suoi bit (0xFFFF a 16 bit) valgono 65535. read() si ritrova
 * quindi a poter scrivere fino a 65535 byte in un buffer da 64 -> stack overflow
 * che sovrascrive l'indirizzo di ritorno salvato di vuln().
 *
 * (read() copia solo i byte EFFETTIVAMENTE disponibili sullo stdin: con un
 * payload di 80 byte ne scrive 80, quanto basta per arrivare all'indirizzo di
 * ritorno. E' il controllo aggirato a rendere possibile la scrittura oltre buf.)
 *
 * Esiste una funzione win() che NON viene mai richiamata sul percorso normale.
 * Sovrascrivendo l'indirizzo di ritorno di vuln() con l'indirizzo di win(),
 * l'esecuzione viene dirottata su win() ("ret2win").
 *
 * Con un n piccolo e positivo (es. 10) e un input corto NON c'e' overflow e
 * win() NON viene chiamata. Un n > 64 viene rifiutato dal controllo.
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
 *
 * --- english ---
 * Teaching program: a signed-integer flaw (CWE-190) bypasses a size check and
 * enables a stack overflow -> ret2win (CWE-121). It reads a length n as a SIGNED
 * 16-bit int (2 raw bytes, little-endian), checks "if (n <= 64)" and then calls
 * read(0, buf, (unsigned short)n) into a char buf[64]. The check looks safe, but
 * n is SIGNED while read()'s 3rd arg is size_t (UNSIGNED): a NEGATIVE n (e.g. -1)
 * passes the "<= 64" check yet, used as an unsigned size, its bits (0xFFFF) mean
 * 65535 -> read() may write far past buf[64] -> the saved return address of
 * vuln() is overwritten. (read() copies only the bytes actually available on
 * stdin: an 80-byte payload writes 80 bytes, enough to reach the return address;
 * it is the bypassed check that allows writing past buf at all.) A win()
 * function, never called on the normal path, opens and prints /root/root.txt;
 * overwriting the return address with win()'s address hijacks execution
 * ("ret2win"). A small positive n (e.g. 10) with a short input does NOT overflow
 * and does NOT call win(); an n > 64 is rejected. Compiled -fno-stack-protector
 * -no-pie on purpose (no canary, fixed addresses). See the solution for the
 * fixes: use size_t/unsigned sizes, check BOTH bounds, reject negatives, bounded
 * reads, -fstack-protector, FORTIFY.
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

/* n arriva come intero CON SEGNO a 16 bit. Il controllo "n <= 64" lo lascia
   passare anche se negativo; usato come dimensione SENZA segno per read(),
   un n negativo NON e' piccolo -> overflow di buf[64]. */
void vuln(short n) {
    char buf[64];
    puts("vuln :: inserisci i dati");
    if (n <= 64) {
        /* <-- la riga vulnerabile: n e' CON SEGNO, ma il 3o argomento di read()
               e' size_t. n negativo passa il controllo "<= 64" e qui, come 16 bit
               SENZA segno, vale fino a 65535: read scrive oltre buf. */
        read(0, buf, (unsigned short)n);
    } else {
        puts("vuln :: lunghezza troppo grande, rifiutata.");
    }
    puts("vuln :: dati ricevuti.");
}

int main(void) {
    short n = 0;
    setvbuf(stdout, NULL, _IONBF, 0);
    puts("== programma didattico: integer overflow -> stack overflow (ret2win) ==");
    puts("vuln :: invia 2 byte = la lunghezza come intero a 16 bit (little-endian)");
    /* leggiamo la lunghezza con I/O GREZZO (read), senza stdio bufferizzato, cosi'
       la read() successiva del payload prende esattamente i byte che restano. */
    if (read(0, &n, sizeof(n)) != (ssize_t)sizeof(n))
        return 0;
    vuln(n);
    puts("ritorno normale: win() non e' stato richiamato.");
    return 0;
}

/*
 * vuln - programma didattico per imparare la ROP (return-oriented programming).
 *
 * Legge dell'input in un buffer di stack piccolo e di dimensione fissa con una
 * lettura NON limitata: read(0, buf, 512) scrive fino a 512 byte in un buffer
 * da 64 -> overflow dello stack (CWE-121 Stack-based Buffer Overflow /
 * CWE-787 Out-of-bounds Write).
 *
 * A differenza del semplice ret2win (dirottare il ritorno su una funzione senza
 * argomenti), qui la funzione bersaglio print_flag() PRETENDE UN ARGOMENTO: una
 * "chiave" che deve valere esattamente 0xC0DECAFE. Non basta saltarci: bisogna
 * anche mettere il valore giusto nel registro del PRIMO argomento.
 *
 * Nella ABI System V x86-64 il primo argomento di una funzione sta in RDI. Ma
 * dopo un overflow noi controlliamo solo lo STACK, non i registri. La ROP
 * risolve il problema riusando un piccolo frammento di codice gia' presente nel
 * binario, un "gadget", che termina con ret:
 *
 *      pop %rdi ; ret
 *
 * Mettendo sullo stack, dopo l'offset, la catena:
 *
 *      [ indirizzo di "pop rdi ; ret" ] [ 0xC0DECAFE ] [ indirizzo di print_flag ]
 *
 * succede questo: vuln() fa ret e salta al gadget; il gadget fa "pop %rdi" e
 * carica 0xC0DECAFE in RDI (il valore era la parola successiva sullo stack),
 * poi "ret" salta a print_flag; print_flag parte con RDI = 0xC0DECAFE, la chiave
 * e' giusta e stampa la flag di root. Abbiamo CONCATENATO del codice esistente e
 * CONTROLLATO UN ARGOMENTO: questa e' la ROP nella sua forma minima.
 *
 * BUG DIDATTICO: compilato di proposito SENZA alcune protezioni moderne
 *   gcc -fno-stack-protector -no-pie
 * cioe' niente stack canary (l'overflow dell'indirizzo di ritorno non viene
 * rilevato) e niente PIE (indirizzi FISSI: print_flag e il gadget stanno sempre
 * allo stesso posto, risolvibili una volta per tutte con nm/objdump). NX RESTA
 * ATTIVO (lo stack non e' eseguibile): per questo NON si puo' iniettare
 * shellcode sullo stack e si e' COSTRETTI a riusare codice -> ROP.
 *
 * print_flag() legge /root/root.txt con I/O di file GREZZO (open/read/write),
 * NON con system()/una shell: cosi' l'euid=root del bit SUID basta a leggere una
 * flag di soli root, senza incappare nel drop di privilegi di dash su Debian.
 */
#include <stdio.h>
#include <unistd.h>
#include <fcntl.h>

/* La chiave attesa dal primo (e unico) argomento di print_flag(). */
#define MAGIC 0xC0DECAFEUL

/*
 * Gadget ROP esplicito ed ETICHETTATO, esportato come simbolo globale
 * "pop_rdi_ret": il suo corpo e' ESATTAMENTE i byte 5f c3, cioe' "pop %rdi ; ret".
 * E' qui per rendere l'esercizio DETERMINISTICO: lo studente trova l'indirizzo
 * del gadget con un semplice `nm`/`objdump` sul simbolo, invece di dover scandire
 * i byte del binario a mano. (In un binario reale un gadget del genere si cerca,
 * p.es. con ROPgadget; qui lo rendiamo ovvio di proposito, a scopo didattico.)
 */
__asm__(
    ".globl pop_rdi_ret\n"
    ".type  pop_rdi_ret, @function\n"
    "pop_rdi_ret:\n"
    "    pop %rdi\n"
    "    ret\n"
    ".size  pop_rdi_ret, .-pop_rdi_ret\n"
);

/* NON richiamata sul percorso normale: e' il bersaglio della ROP. Pretende un
   argomento (la chiave). Gira come root (bit SUID) e, con la chiave giusta,
   stampa la flag di root su stdout. */
void print_flag(unsigned long key) {
    if (key != MAGIC) {
        static const char bad[] = "print_flag :: chiave errata\n";
        write(2, bad, sizeof(bad) - 1);
        _exit(1);
    }
    char flag[128];
    int fd = open("/root/root.txt", O_RDONLY);
    if (fd < 0) {
        /* chiave giusta ma niente permessi (es. provato senza SUID/root):
           questo messaggio conferma comunque che la catena ROP ha funzionato. */
        static const char err[] =
            "print_flag :: chiave corretta, ma impossibile aprire /root/root.txt\n";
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
    puts("== programma didattico: ROP (return-oriented programming) ==");
    vuln();
    puts("ritorno normale: print_flag() non e' stato richiamato.");
    return 0;
}

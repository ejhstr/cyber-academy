// main.js — modulo dell'app, servito da GET /src/main.js dalla radice del
// progetto /app/public (l'allow-list dei file che il dev server puo' servire).
// main.js — the app module, served by GET /src/main.js from the project root
// /app/public (the allow-list of files the dev server is allowed to serve).
const el = document.getElementById("app");
if (el) {
  el.textContent = "devkit dev server — hot module reload attivo / running";
}
export const version = "1.0.0";

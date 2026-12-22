<script>
  // Credits for the vulnerability feeds. The NVD asks apps to show its sentence word for word,
  // so it stays in English; GitHub's data is CC BY 4.0 and needs a visible attribution.
  import { t } from '../lib/i18n.svelte.js'
  const SOURCES = [
    { name: 'NVD', url: 'https://nvd.nist.gov/' },
    { name: 'CISA KEV', url: 'https://www.cisa.gov/known-exploited-vulnerabilities-catalog' },
    { name: 'GitHub Advisory Database', url: 'https://github.com/advisories', lic: 'CC BY 4.0', licUrl: 'https://creativecommons.org/licenses/by/4.0/' },
    { name: 'Exploit-DB', url: 'https://www.exploit-db.com/' },
    { name: 'MITRE CWE™', url: 'https://cwe.mitre.org/' },
  ]
</script>

{#snippet out(url, text)}<a href={url} target="_blank" rel="noopener noreferrer">{text}</a>{/snippet}

<footer class="credits tiny faint">
  <p lang="en">This product uses the NVD API but is not endorsed or certified by the NVD.</p>
  <p>{t('news.credits.src')}: {#each SOURCES as s, i}{i ? ', ' : ''}{@render out(s.url, s.name)}{#if s.lic}{' ('}{@render out(s.licUrl, s.lic)}{')'}{/if}{/each}. {t('news.credits.own')}</p>
</footer>

<style>
  .credits { margin-top: 32px; padding-top: 14px; border-top: 1px solid var(--line); max-width: 760px; line-height: 1.5; }
  .credits p { margin: 0 0 4px; }
  .credits a { color: inherit; text-decoration: underline; text-underline-offset: 2px; }
</style>

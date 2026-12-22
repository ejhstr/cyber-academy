<script>
  // The station sign: a band in the line's colour (set data-line on a parent).
  let { chip = '', code = '', title = '', side = '', sideHref = '' } = $props()
</script>

<header class="band">
  <div class="band-in">
    <span class="chip l inv" aria-hidden="true">{chip}</span>
    <h1>{#if code}<span class="h-code">{code}</span>{/if}{title}</h1>
    {#if side}
      {#if sideHref}<a class="side" href={sideHref}>{side}</a>{:else}<span class="side">{side}</span>{/if}
    {/if}
  </div>
</header>

<style>
  .band { background: var(--c); color: var(--on); --focus: var(--on); }
  .band-in { max-width: 1240px; margin: 0 auto; padding: 18px 32px; min-height: 84px; display: flex; align-items: center; gap: 16px; }
  .inv { background: var(--on); color: var(--c); }
  h1 { color: var(--on); font-size: 1.625rem; line-height: 1.15; min-width: 0; }
  .h-code { font-stretch: 82%; font-weight: 600; font-size: 0.72em; letter-spacing: 0.04em; margin-right: 0.55em; white-space: nowrap; }
  .side {
    margin-left: auto; flex: none; color: var(--on); font: 650 0.8125rem/1.2 var(--sans); font-stretch: 85%;
    letter-spacing: 0.08em; text-transform: uppercase; text-align: right;
  }
  a.side:hover { text-decoration: underline; text-decoration-color: currentColor; }
  @media (max-width: 720px) {
    .band-in { flex-wrap: wrap; padding: 14px 16px; min-height: 0; gap: 8px 12px; }
    h1 { font-size: 1.4375rem; flex: 1 1 calc(100% - 56px); }
    .side { margin-left: 52px; flex: 0 1 calc(100% - 52px); min-width: 0; text-align: left; font-size: 0.75rem; }
  }
</style>

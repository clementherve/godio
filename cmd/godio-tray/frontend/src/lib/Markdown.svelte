<script lang="ts">
  // Notes are written by a model from what people said, so they are shown as
  // text with a little formatting: no raw HTML, no image, no live link.
  import DOMPurify from 'dompurify'
  import { marked } from 'marked'

  let { text }: { text: string } = $props()
  const html = $derived(
    DOMPurify.sanitize(marked.parse(text.replace(/&/g, '&amp;').replace(/</g, '&lt;'), { async: false, gfm: true }), {
      ALLOWED_TAGS: ['h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'p', 'ul', 'ol', 'li', 'strong', 'em', 'del', 'code', 'pre', 'blockquote', 'hr', 'br', 'input', 'table', 'thead', 'tbody', 'tr', 'th', 'td'],
      ALLOWED_ATTR: ['type', 'checked', 'disabled', 'start'],
    }),
  )
</script>

<!-- eslint-disable-next-line svelte/no-at-html-tags -->
<div class="md">{@html html}</div>

<style>
  .md { max-width: 72ch; line-height: 1.6; overflow-wrap: anywhere; }
  .md :global(:is(h1, h2, h3, h4, h5, h6)) { font-size: 15px; margin: 22px 0 6px; }
  .md :global(:first-child) { margin-top: 0; }
  .md :global(:is(p, ul, ol, pre, table)) { margin: 0 0 10px; }
  .md :global(:is(ul, ol)) { padding-left: 22px; }
  .md :global(li:has(> input)) { list-style: none; margin-left: -22px; }
  .md :global(li > input) { margin-right: 8px; vertical-align: -3px; opacity: 1; }
  .md :global(code) { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 0.93em; }
  .md :global(:is(th, td)) { border-bottom: 1px solid var(--line); padding: 4px 12px 4px 0; text-align: left; }
</style>

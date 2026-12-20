import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

export default defineConfig({
  plugins: [svelte()],
  // Everything is a file of its own: the page's security policy allows no
  // inline script and no data: font.
  build: { target: 'es2022', assetsInlineLimit: 0, modulePreload: false },
})

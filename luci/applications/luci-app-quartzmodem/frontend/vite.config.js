import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';

/*
 * Output: IIFE app.js + app.css committed under root/www/luci-static/resources/quartzmodem/.
 * Entry contract: window.QuartzModem.mount(el, host) (see ../root/www/.../view/quartzmodem/app.js).
 * No Tailwind, no external runtime; the theme supplies --qz-* tokens.
 */
export default defineConfig({
  plugins: [vue()],

  /* Shared frontend source layer (repo-level frontend-shared/, dev-only). */
  resolve: {
    alias: { '@shared': fileURLToPath(new URL('../../../../frontend-shared', import.meta.url)) }
  },

  define: {
    'process.env.NODE_ENV': JSON.stringify('production'),
    __VUE_OPTIONS_API__: false,
    __VUE_PROD_DEVTOOLS__: false,
    __VUE_PROD_HYDRATION_MISMATCH_DETAILS__: false
  },

  build: {
    outDir: '../root/www/luci-static/resources/quartzmodem',
    emptyOutDir: true,
    target: 'es2019',
    cssCodeSplit: false,
    minify: 'esbuild',
    sourcemap: false,
    reportCompressedSize: true,
    lib: {
      entry: 'src/main.js',
      name: 'QuartzModem',
      formats: ['iife'],
      fileName: () => 'app.js',
      cssFileName: 'app'
    },
    rollupOptions: {
      output: { inlineDynamicImports: true }
    }
  }
});

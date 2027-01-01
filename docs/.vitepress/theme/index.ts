import DefaultTheme from 'vitepress/theme'
import type { Theme } from 'vitepress'
import Shot from './Shot.vue'

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component('Shot', Shot)
  },
} satisfies Theme

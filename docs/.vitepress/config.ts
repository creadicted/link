import { defineConfig } from 'vitepress'

// GitHub Pages serves the project at /<repo>/. Override with DOCS_BASE for other hosts.
const base = process.env.DOCS_BASE ?? '/link/'

export default defineConfig({
  title: 'Link',
  description: 'A small issue tracker for one person and their coding agents',
  base,
  cleanUrls: true,
  head: [['link', { rel: 'icon', type: 'image/svg+xml', href: base + 'favicon.svg' }]],
  themeConfig: {
    logo: '/favicon.svg',
    nav: [
      { text: 'Guide', link: '/getting-started' },
      { text: 'GitHub', link: 'https://github.com/creadicted/link' },
    ],
    sidebar: [
      { text: 'Start', items: [
        { text: 'Install and run', link: '/install' },
        { text: 'Getting started', link: '/getting-started' },
      ] },
      { text: 'Working with Link', items: [
        { text: 'Catch up and inbox', link: '/catch-up' },
        { text: 'Projects', link: '/projects' },
        { text: 'Issues', link: '/issues' },
        { text: 'Views and plan', link: '/views' },
      ] },
      { text: 'Agents', items: [
        { text: 'Connect an agent', link: '/agents' },
      ] },
    ],
    search: { provider: 'local' },
    outline: [2, 3],
  },
})

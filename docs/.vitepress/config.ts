import { defineConfig } from 'vitepress'

// GitHub Pages serves the project at /<repo>/. Override with DOCS_BASE for other hosts.
export default defineConfig({
  title: 'Link',
  description: 'A small issue tracker for one person and their coding agents',
  base: process.env.DOCS_BASE ?? '/link/',
  cleanUrls: true,
  appearance: 'dark',
  themeConfig: {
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

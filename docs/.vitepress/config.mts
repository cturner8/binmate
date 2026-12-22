import { defineConfig } from "vitepress";

// https://vitepress.dev/reference/site-config
export default defineConfig({
  title: "binmate",
  description:
    "A cross-platform binary manager for installing and switching between versions of command-line tools from GitHub releases.",
  srcDir: "./src",
  cleanUrls: true,
  lastUpdated: true,

  head: [
    [
      "link",
      {
        rel: "icon",
        type: "image/png",
        href: "/favicon-96x96.png?v=20261213",
        sizes: "96x96",
      },
    ],
    [
      "link",
      { rel: "icon", type: "image/svg+xml", href: "/favicon.svg?v=20261213" },
    ],
    ["link", { rel: "shortcut icon", href: "/favicon.ico?v=20261213" }],
    [
      "link",
      {
        rel: "apple-touch-icon",
        sizes: "180x180",
        href: "/apple-touch-icon.png?v=20261213",
      },
    ],
    ["meta", { name: "apple-mobile-web-app-title", content: "binmate" }],
    ["link", { rel: "manifest", href: "/site.webmanifest?v=20261213" }],
    ["meta", { name: "theme-color", content: "#F97316" }],
    ["meta", { name: "og:type", content: "website" }],
    ["meta", { name: "og:title", content: "binmate" }],
    [
      "meta",
      {
        name: "og:description",
        content: "A cross-platform binary manager for command-line tools.",
      },
    ],
  ],

  vite: {
    server: {
      port: 31560,
      host: "127.0.0.1",
    },
  },

  themeConfig: {
    siteTitle: false,
    logo: {
      light: "/logo-wordmark-light.svg",
      dark: "/logo-wordmark-dark.svg",
      alt: "binmate logo",
    },
    // https://vitepress.dev/reference/default-theme-config
    nav: [
      { text: "Home", link: "/" },
      { text: "Guide", link: "/guide/introduction" },
      { text: "Reference", link: "/reference/cli" },
      {
        text: "Releases",
        link: "https://github.com/cturner8/binmate/releases",
      },
    ],

    sidebar: {
      "/guide/": [
        {
          text: "Getting Started",
          items: [
            { text: "Introduction", link: "/guide/introduction" },
            { text: "Installation", link: "/guide/installation" },
            { text: "Usage", link: "/guide/usage" },
          ],
        },
        {
          text: "Using binmate",
          items: [
            { text: "The Interface", link: "/guide/interface" },
            { text: "Configuration", link: "/guide/configuration" },
            { text: "Authentication", link: "/guide/authentication" },
          ],
        },
        {
          text: "Contributing",
          items: [
            { text: "Testing", link: "/contributing/testing" },
            { text: "Releasing", link: "/contributing/releasing" },
          ],
        },
      ],
      "/reference/": [
        {
          text: "Reference",
          items: [
            { text: "CLI Commands", link: "/reference/cli" },
            { text: "Providers", link: "/reference/providers" },
            { text: "Installation Formats", link: "/reference/formats" },
            { text: "Configuration", link: "/reference/configuration" },
            { text: "Database", link: "/reference/database" },
            { text: "Architecture", link: "/reference/architecture" },
          ],
        },
      ],
      "/contributing/": [
        {
          text: "Contributing",
          items: [
            { text: "Testing", link: "/contributing/testing" },
            { text: "Releasing", link: "/contributing/releasing" },
          ],
        },
      ],
    },

    socialLinks: [
      { icon: "github", link: "https://github.com/cturner8/binmate" },
    ],

    editLink: {
      pattern: "https://github.com/cturner8/binmate/edit/dev/docs/src/:path",
      text: "Edit this page on GitHub",
    },

    search: {
      provider: "local",
    },

    footer: {
      message: "Released under the MIT License.",
      copyright: "Copyright © 2026 cturner8",
    },
  },
});

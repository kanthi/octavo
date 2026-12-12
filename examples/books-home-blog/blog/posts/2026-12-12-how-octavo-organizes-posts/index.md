---
title: "How Octavo Organizes Posts and Images"
date: 2026-12-12
tags: [octavo, architecture, go]
summary: "Using per-post img/ folders and shared blog/images/ for clean, portable Markdown."
---

When a post needs its own diagrams or screenshots, place it in a folder under `blog/posts/` with an `img/` subfolder:

```text
blog/posts/2026-12-12-how-octavo-organizes-posts/
  index.md
  img/
    architecture.svg
```

Then reference the image with a clean relative path that works in both your editor and the built site:

![Octavo site layout](img/architecture.svg)

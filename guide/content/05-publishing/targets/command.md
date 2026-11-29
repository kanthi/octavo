# Any command

For a host with its own upload tool, run that tool. `{dir}` is replaced with the folder of the built book:

```yaml
publish:
  cloudflare:
    type: command
    run: npx wrangler pages deploy {dir} --project-name my-book
```

More examples:

```yaml
publish:
  netlify:
    type: command
    run: netlify deploy --prod --dir {dir}
  s3:
    type: command
    run: aws s3 sync {dir} s3://my-bucket/book --delete
```

| Setting | Meaning |
|---|---|
| `run` | The command line. It runs in the book's folder, through `sh`. |

The command also gets the built folder in the `OCTAVO_SITE_DIR` environment variable, for scripts.

> [!TIP]
> Keep keys out of `octavo.yml`: upload tools read them from the environment, such as `CLOUDFLARE_API_TOKEN` for Wrangler. Give such a token only the rights it needs (for Cloudflare, *Cloudflare Pages: Edit*). In CI, name an exact tool version (`npx wrangler@` and the version you tested), so a new release cannot change a publish unasked.

To send extra HTTP headers from Cloudflare Pages or Netlify, add a `_headers` file to the book and list it under `resources:` of the website format, so it is copied to the top of the built site:

```text
/*
  X-Content-Type-Options: nosniff
  Referrer-Policy: strict-origin-when-cross-origin
  Permissions-Policy: camera=(), microphone=(), geolocation=()
```

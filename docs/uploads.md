# Upload defaults, clipboard uploads and file previews

**English** | [Italiano](uploads-it.md)

## Configurable upload defaults

Set optional environment variables on the server:

```yaml
environment:
  GOKAPI_DEFAULT_DOWNLOADS: "10"
  GOKAPI_DEFAULT_EXPIRY_DAYS: "30"
```

| Variable | Unset default | Special value |
| --- | --- | --- |
| GOKAPI_DEFAULT_DOWNLOADS | 1 | 0 = unlimited downloads |
| GOKAPI_DEFAULT_EXPIRY_DAYS | 14 | 0 = no expiry |

Use non-negative integers; negative values fall back to the built-in defaults. Recreate/restart the process after changing its environment. Values are not written to config.json. The upload UI uses server defaults unless the browser has saved previous choices; explicit upload values take precedence. Clear that site's stored upload preferences or set the values manually if the UI retains an old choice. Public upload requests retain their own expiry and file-count rules.

Regular uploads to `POST /api/files/add` use the corresponding multipart form fields. Chunk completion at `POST /api/chunk/complete` uses headers `allowedDownloads` and `expiryDays`. Omitting those inputs selects the configured server defaults; explicitly passing 0 selects unlimited. For chunk completion, expiryDays above 100000 also selects unlimited expiry, as in the inherited API behavior. Other API operations (e.g. editing or duplicating existing shares) retain their existing semantics. See [OpenAPI](../openapi.json).

```bash
# Explicit values override server defaults.
curl -X POST 'https://files.example.org/api/files/add' \
  -H "apikey: $GOKAPI_API_KEY" \
  -F 'file=@example.txt' \
  -F 'allowedDownloads=0' \
  -F 'expiryDays=7'
```

Omit the last two form fields to use the configured server defaults. The key must have upload permission, and the account's encryption policy must permit plaintext API uploads. See [per-user encryption](encryption-policy.md).

## Clipboard uploads (desktop and mobile)

1. Copy a file, an image, a URL or text from another application.
2. Open the authenticated upload page or a public file request.
3. Set upload options first on the admin page, then tap **Paste from clipboard** (or Ctrl/Cmd+V on desktop outside input fields).
4. If the browser denies clipboard access, touch and hold the visible native paste field and choose Paste. Use the normal file picker if the source app does not expose file bytes.
5. Admin uploads are queued immediately with the current settings; public file requests require clicking **Upload Files**.

Programmatic clipboard reading requires a secure context (HTTPS or localhost) and browser permission. The native paste event is the fallback where programmatic reading is unavailable. Text and links are UTF-8 files named `pasted-text.txt` and `pasted-link.txt`. Existing binary filenames are preserved when supplied; otherwise a name such as `pasted-image.png` is generated from MIME type. Multiple representations of one clipboard item are not intentionally uploaded twice. Normal text input, password fields and open modals retain their ordinary paste behavior.

iOS Safari and Android Chrome can expose only text or images for some source apps, especially file managers. Browser support for arbitrary binary clipboard content is not guaranteed. The feature uses the existing upload/encryption pipeline, respects upload limits and does not bypass strict E2EE restrictions.

## Public download previews

The download page shows **Preview** for supported formats that are within size limits and do not require client-side decryption. Open it to retrieve the file through the normal protected download endpoint.

| Format | Examples | Maximum size |
| --- | --- | --- |
| Plain text and source | txt, log, csv, tsv, json, xml, yaml, yml, toml, ini, conf, cfg, html, htm, svg, css, js, ts, py, go, sh, ps1, sql, c, cpp, h, java, rs, rb, php; text/* | 1 MiB |
| Markdown | md, markdown, mdown, mkd; text/markdown | 1 MiB |
| Images | jpg, jpeg, png, gif, webp, avif, bmp, ico, tif, tiff, heic, heif | 128 MiB |
| PDF | pdf | 128 MiB |
| Audio | mp3, m4a, aac, wav, ogg, oga, opus, flac, aif, aiff | 128 MiB |
| Video | mp4, m4v, webm, mov, ogv, mkv, avi | 128 MiB |

Recognized file extensions and supported MIME types determine the preview. Rendering of images, PDF and media depends on native browser/codec support; a recognized extension does not guarantee playback. Files above the limit, encrypted files needing client decryption and unsupported formats can be downloaded normally. The limits are fixed in the current implementation, not environment settings.

### Download accounting and protection

- Opening a preview fetches the file and consumes one download allowance. **Save file** saves the already fetched bytes locally without another request. A later fresh preview/download may consume another allowance.
- Password-protected and expired links remain subject to existing server checks. A preview is not a bypass for a file password.
- Preview reads are bounded by both the configured fixed format limit and the advertised file size.
- HTML and SVG are rendered as source text rather than executed as active documents. Markdown uses safe DOM text/nodes, supports headings, paragraphs, emphasis, links, lists, quotes, code, tables and horizontal rules, and does not execute raw HTML or fetch remote images. Formatting of very long documents is bounded. Only HTTP(S) Markdown links are made clickable.
- The server does not transcode media or send preview content to external services. The browser holds the fetched data in memory.
- For S3/presigned redirects, CORS must allow the public Gokapi origin to read the response. A failed preview may still consume an allowance if the download request reached the server; use the standard download flow if necessary.

See the [preview implementation](../internal/webserver/web/static/js/file_preview.js) and [clipboard implementation](../internal/webserver/web/static/js/all_public.js) for the exact supported formats and behavior.

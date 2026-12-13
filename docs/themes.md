# Instance appearance

**English** | [Italiano](themes-it.md)

The **Appearance** page is available only to the Super Admin when application authentication is enabled. Choose Default, Midnight Blue, Forest, Burgundy or Graphite; each includes a coordinated local background. Default preserves the original Gokapi background and styling. Override page, surface and accent colors, choose a different background or no image, and set the image size, position and overlay. The editor previews changes locally before Save. Cancel discards unsaved changes; Reset defaults restores the original Gokapi appearance. Changes apply on subsequent page loads without restarting or logging users out.

## Persistence and manual configuration

The application stores settings in `theme.json` next to the main configuration file, with custom backgrounds in `theme-backgrounds/`. Keep the existing configuration volume persistent in Docker. A missing file uses the original appearance; an invalid file logs a warning and falls back to default. On read-only volumes the selected theme can be rendered but cannot be saved from the editor.

Example `theme.json`:

```json
{
  "Preset": "midnight",
  "BackgroundColor": "#101c30",
  "SurfaceColor": "#1d304b",
  "AccentColor": "#60a5fa",
  "BackgroundImage": "midnight",
  "BackgroundSize": "cover",
  "BackgroundPosition": "center",
  "BackgroundOverlay": 20
}
```

Manual changes are read on startup. Supply the complete settings object when editing manually; missing or invalid fields can cause fallback to Default. Preset IDs: `default`, `midnight`, `forest`, `burgundy`, `graphite`. The background can be any preset ID or `none`. For a custom background, use the editor rather than editing the generated content hash. Colors use six-digit RGB hex notation. Background and surface must have at least 4.5:1 contrast with white text; the accent button text color is selected automatically. Size is `cover` or `contain`, position is `center`, `top` or `bottom`, and overlay is an integer percentage between 0 and 100.

## Preset reference

| Preset ID | Background | Surface | Accent | Image | Overlay |
| --- | --- | --- | --- | --- | --- |
| default | #212529 | #212529 | #0d6efd | default (original JPG) | 0% |
| midnight | #101c30 | #1d304b | #60a5fa | midnight | 20% |
| forest | #14251d | #203b2d | #4ade80 | forest | 20% |
| burgundy | #29171f | #402630 | #e879a0 | burgundy | 20% |
| graphite | #141414 | #262626 | #b0b0b0 | graphite | 20% |

All preset defaults use cover and center. Selecting a preset in the editor loads its coordinated values; each can be overridden.

| JSON field | Accepted values |
| --- | --- |
| Preset | default, midnight, forest, burgundy, graphite |
| BackgroundColor | #RRGGBB, minimum 4.5:1 white-text contrast |
| SurfaceColor | #RRGGBB, minimum 4.5:1 white-text contrast |
| AccentColor | #RRGGBB, black/white button text chosen for contrast |
| BackgroundImage | Built-in preset ID, none, or the generated custom- followed by 64 lowercase hex characters |
| BackgroundSize | cover, contain |
| BackgroundPosition | center, top, bottom |
| BackgroundOverlay | Integer 0–100; ignored for solid backgrounds |

Theme configuration is per instance, not per user. The editor is available only when application authentication is enabled and the actor is Super Admin. The public `/theme.css` and `/theme/background/{id}` routes are intentionally available before login; `GET/POST /appearance` is protected. The browser preview is local and Save persists settings; Cancel discards them. Mobile theme-color metadata can tint compatible browsers. Backgrounds should not contain private information.

## Images and security

Upload JPEG or PNG (maximum 5 MiB and 12 megapixels). The server decodes and re-encodes each image as JPEG, flattening transparency onto black and stripping metadata. Custom images are stored by SHA-256 content hash and removed when replaced or reset. Images and theme CSS are public so login, TOTP and shared download pages have the same appearance. Never upload sensitive imagery. External URLs and arbitrary CSS input are intentionally unsupported. If authentication is disabled, configure the theme locally instead.

Theme settings and image files are independent of the database, user credentials, encryption settings and sessions. Save and reset use CSRF protection and atomic writes. Existing `custom/custom.css` is loaded after the theme stylesheet, including on account security pages. Theme CSS bypasses caches; custom background URLs change when content changes. Reverse proxy deployments with a path prefix use relative URLs. Existing default favicon customization is unchanged. Mobile browser tint support depends on the browser.

## Tests

The existing CI runs theme persistence, validation, authorization and HTTP tests, the theme race tests and responsive browser tests using Chromium and WebKit. Browser tests include preview, save, cancel, custom backgrounds, reset and prefixed routes.

Custom template overrides in a local `templates/` directory should be updated to include the new theme header and Appearance page, or removed to use the embedded templates.

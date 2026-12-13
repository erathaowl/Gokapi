# Instance appearance

The **Appearance** page is available only to the Super Admin when application authentication is enabled. Choose Default, Midnight Blue, Forest, Burgundy or Graphite; each includes a coordinated local background. Override page, surface and accent colors, choose a different background or no image, and set the image size, position and overlay. The editor previews changes locally before Save. Cancel discards unsaved changes; Reset defaults restores the original Gokapi appearance. Changes apply on subsequent page loads without restarting or logging users out.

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

Manual changes are read on startup. Preset IDs: `default`, `midnight`, `forest`, `burgundy`, `graphite`. The background can be any preset ID or `none`. For a custom background, use the editor rather than editing the generated content hash. Colors use six-digit RGB hex notation. Background and surface must have at least 4.5:1 contrast with white text; the accent button text color is selected automatically. Size is `cover` or `contain`, position is `center`, `top` or `bottom`, and overlay is an integer percentage between 0 and 100.

## Images and security

Upload JPEG or PNG (maximum 5 MiB and 12 megapixels). The server decodes and re-encodes each image as JPEG, flattening transparency onto black and stripping metadata. Custom images are stored by SHA-256 content hash and removed when replaced or reset. Images and theme CSS are public so login, TOTP and shared download pages have the same appearance. Never upload sensitive imagery. External URLs and arbitrary CSS input are intentionally unsupported. If authentication is disabled, configure the theme locally instead.

Theme settings and image files are independent of the database, user credentials, encryption settings and sessions. Save and reset use CSRF protection and atomic writes. Existing `custom/custom.css` is loaded after the theme stylesheet, including on account security pages. Theme CSS bypasses caches; custom background URLs change when content changes. Reverse proxy deployments with a path prefix use relative URLs. Existing default favicon customization is unchanged. Mobile browser tint support depends on the browser.

## Tests

The existing CI runs theme persistence, validation, authorization and HTTP tests, the theme race tests and responsive browser tests using Chromium and WebKit. Browser tests include preview, save, cancel, custom backgrounds, reset and prefixed routes.

Custom template overrides in a local `templates/` directory should be updated to include the new theme header and Appearance page, or removed to use the embedded templates.

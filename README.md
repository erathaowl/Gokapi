# Gokapi (custom fork)

[![Documentation Status](https://readthedocs.org/projects/gokapi/badge/?version=latest)](https://gokapi.readthedocs.io/en/stable/?badge=stable)
[![Go Report Card](https://goreportcard.com/badge/github.com/forceu/gokapi)](https://goreportcard.com/report/github.com/forceu/gokapi)
[![Coverage](https://img.shields.io/badge/Go%20Coverage-83%25-brightgreen.svg?longCache=true&style=flat)](https://github.com/jpoles1/gopherbadger)
[![Custom image build](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml/badge.svg)](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml)

This is a customized fork of [Forceu/Gokapi](https://github.com/Forceu/Gokapi), adding configurable upload limits, file previews, TOTP authentication, native passkeys, mobile clipboard uploads and automated Docker images in [GitHub Container Registry](https://github.com/erathaowl/Gokapi/pkgs/container/gokapi).

**Gokapi** is a modern, self-hosted alternative to Firefox Send that puts you in control of your file sharing. Built with Go, it combines simplicity with powerful features like automatic file expiration, end-to-end encryption, and flexible cloud storage support.

### Available for:

- **Bare Metal** (Linux/macOS/Windows)
- **Docker (this fork)**: `ghcr.io/erathaowl/gokapi` ([image builds](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml))
- **Official upstream Docker image**: [f0rc3/gokapi on Docker Hub](https://hub.docker.com/r/f0rc3/gokapi)

## Features

- **Expiring file shares:** Automatically removed after a set number of downloads or days
- **User management with roles:** Fine-grained permission control, only registered users can upload
- **File requests:** A shareable URL lets external parties upload files, visible only to the URL’s creator
- **File deduplication:** Identical files use no extra space
- **Cloud storage support:** AWS S3 (or S3 compatible like Backblaze B2), optional
- **Built-in encryption:** Including end-to-end encrypted uploads
- **OpenID Connect support:** Integrate with identity providers like Authelia or Keycloak
- **REST API:** For automation and integration into other systems
- **Customizable UI:** Adjust look and feel with custom CSS and JavaScript

---

## Configurable upload defaults

Set these optional environment variables to change the defaults for new uploads:

```yaml
environment:
  GOKAPI_DEFAULT_DOWNLOADS: "10"
  GOKAPI_DEFAULT_EXPIRY_DAYS: "30"
```

The defaults are 1 download and 14 days when the variables are unset. Set either variable to `0` for an unlimited number of downloads or no expiration. These values apply to uploads through the web interface and API requests that omit the corresponding parameter. Explicit upload limits take precedence, and the web interface keeps any existing preferences stored in the browser.

## Clipboard uploads

Copy text, a link, an image or a file in another app, then open Gokapi and tap **Paste from clipboard** on the upload page or a public file request. Desktop Ctrl/Cmd+V continues to work. If the browser denies clipboard access, touch and hold the displayed paste field and choose Paste. Clipboard access requires HTTPS for the button; the native paste field also works where programmatic reading is unavailable.

Text and links become UTF-8 text files. Images and other binary files are uploaded when the browser exposes their bytes. Safari on iOS and Chrome on Android may expose only text or images, especially when copying from a file manager. Use the existing file picker for documents or other files that cannot be pasted. Admin uploads start immediately with the current upload settings; public file requests require clicking **Upload Files**.

## File previews

The public download page includes an optional **Preview** button for images, plain text, Markdown, PDF, audio and video. Previews are rendered locally in the browser; media and PDF previews use the browser's native support. Text and Markdown previews are limited to 1 MiB, and image, PDF and media previews to 128 MiB. Markdown supports common formatting, lists, tables and code blocks; raw HTML and remote images are not executed or loaded.

Opening a preview counts as one download. The **Save file** button then saves the already loaded bytes without using another download. Existing password and expiry checks still apply. Files requiring client-side decryption are not previewed; their existing encrypted download flow remains unchanged. Object-storage previews require CORS to permit the download request. Unsupported formats or codecs can still be downloaded normally.

## Native passkeys

With internal authentication and an HTTPS public Server URL, open **Security** to register one or more WebAuthn passkeys. Sign in without a username or password using a password manager, Windows Hello, a compatible hardware security key or a nearby phone (browser-managed QR flow). Enrollment requires your current password and, if enabled, your TOTP or recovery code. See [passkey setup and recovery](docs/passkeys.md).

## Two-factor authentication (TOTP)

With internal username/password authentication and a configured HTTPS server URL, each user can enable TOTP under **Security**. Scan the QR code with a standard authenticator, confirm one code, and store the ten single-use recovery codes securely. Subsequent password logins require a valid authenticator or recovery code. An enrolled, user-verified passkey is an alternative to password + TOTP. Changing MFA settings revokes previous sessions and temporary API tokens; permanent API keys and public file shares are unaffected.

TOTP credentials are encrypted and persisted in SQLite or Redis. Back up the database together with the private `totp.key` file in the persistent configuration directory. See [TOTP setup, recovery and operational precautions](docs/totp.md).

## Landing page redirect

The root URL and `/index` redirect directly to the configured Index redirection URL. An empty, invalid or self-referencing destination falls back to the local login page, preventing redirect loops. External destinations and deployments under a reverse-proxy path prefix remain supported.

## Custom Docker images

The workflow builds the selected branch of this fork, including all its customizations, and publishes Linux AMD64/ARM64 images to GHCR after tests pass.

| Build | Tags |
| --- | --- |
| `master` (push, nightly or manual without custom tag) | `latest`, `2.5.0` (current `FORK_VERSION`), `dev`, `master` |
| First successful master build of a new fork version | Immutable `vX.Y.Z` and matching GitHub Release, in addition to the moving tags |
| Other branch, e.g. `feature/totp` | `feature-totp` |
| Manual run with `tag=testing` | `testing` only |

`latest` always follows tested fork master. The numeric version tag follows master at the current fork version; the `vX.Y.Z` image and GitHub source tag remain immutable. Historical `vX.Y.Z-fork` releases and images retain their original tags. The web footer displays the fork version embedded from `FORK_VERSION` and links to this repository. Upstream API and CLI version metadata remain independent. Branch names are sanitized to valid Docker tags. Stable aliases and release tags cannot be overwritten by non-master builds.

Open [Build custom Gokapi images](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml), select the desired branch and optionally specify a Docker tag. Leave the input empty for the default tags.

Nightly upstream synchronization remains separate. Direct builds of upstream-only source have been retired so the production tag cannot lose fork authentication features. Historical images without TOTP must not be used once MFA is enabled.

See [automation details](docs/custom-release-automation.md) and [GitHub Releases](https://github.com/erathaowl/Gokapi/releases).

## Getting Started

You can deploy Gokapi in seconds using Docker or directly on your system.

[Installation Guide](https://gokapi.readthedocs.io/en/latest/setup.html)  
[Usage Instructions](https://gokapi.readthedocs.io/en/latest/usage.html)

**Want to give it a try?**

Start this customized Gokapi image with Docker using the `latest` image:

```bash
docker run --rm \
  --name gokapi \
  -v gokapi-data:/app/data \
  -v gokapi-config:/app/config \
  -p 127.0.0.1:53842:53842 \
  -e TZ=UTC \
  ghcr.io/erathaowl/gokapi:latest
```

Then visit ``http://localhost:53842/setup`` and follow the setup wizard.



## Screenshots
**Main Menu**

<a href="https://github.com/user-attachments/assets/d805a88b-dc74-4c39-bed6-ec31b9c3e17f" target="_blank">
  <img width="300" alt="image" src="https://github.com/user-attachments/assets/d805a88b-dc74-4c39-bed6-ec31b9c3e17f" />

</a>

**File Requests**

<a href="https://github.com/user-attachments/assets/a6565cf8-bd2d-4027-a150-673aa93d4502" target="_blank">
 <img width="300"  alt="image" src="https://github.com/user-attachments/assets/a6565cf8-bd2d-4027-a150-673aa93d4502" />
</a>



**User Overview**

<a href="https://github.com/user-attachments/assets/cbc738e4-75ae-4647-8178-da735f74a86f" target="_blank">
  <img width="300" alt="image" src="https://github.com/user-attachments/assets/cbc738e4-75ae-4647-8178-da735f74a86f" />
</a>


**API Overview**

<a href="https://github.com/user-attachments/assets/c480af8e-772c-4f8b-9f0e-28c8aceb9b49" target="_blank">
  <img width="300" alt="image" src="https://github.com/user-attachments/assets/c480af8e-772c-4f8b-9f0e-28c8aceb9b49" />
</a>

**Status Overview**

<a href="https://github.com/user-attachments/assets/70d5ab07-e60f-48d5-8739-fa038129e5ae" target="_blank">
<img width="300" alt="image" src="https://github.com/user-attachments/assets/70d5ab07-e60f-48d5-8739-fa038129e5ae" />
</a>


**Download Link**

<a href="https://github.com/user-attachments/assets/fd9c032b-733d-4657-9f42-f751b2634e02" target="_blank">
  <img width="300" alt="image" src="https://github.com/user-attachments/assets/fd9c032b-733d-4657-9f42-f751b2634e02" />

</a>

---

## System Requirements

### Minimum
- **CPU**: 1 core
- **RAM**: 256 MB
- **Storage**: 100 MB + file storage
- **OS**: Linux, macOS, Windows

### Recommended  
- **CPU**: 2+ cores
- **RAM**: 512 MB+
- **Storage**: SSD strongly recommended

## Development

### Building from Source

```bash
# Clone the repository
git clone https://github.com/erathaowl/Gokapi.git
cd gokapi

# Build the binary
make build

# Run tests
make test

# Build Docker image
docker build -t gokapi:local .
```

## License

This project is licensed under the AGPL3 - see the [LICENSE.md](LICENSE.md) file for details

## Contributors
<a href="https://github.com/forceu/gokapi/graphs/contributors">
  <img src="https://contributors-img.web.app/image?repo=forceu/gokapi" />
</a>



## Donations

As with all Free software, the power is less in the finances and more in the collective efforts. I really appreciate every pull request and bug report offered up by our users! If however, you're not one for coding/design/documentation, and would like to contribute financially, you can do so with the link below. Every help is very much appreciated!

[![paypal](https://img.shields.io/badge/Donate-PayPal-green.svg)](https://www.paypal.com/cgi-bin/webscr?cmd=_donations&business=donate@bulling.mobi&lc=US&item_name=BarcodeBuddy&no_note=0&cn=&currency_code=EUR&bn=PP-DonationsBF:btn_donateCC_LG.gif:NonHosted) [![LiberaPay](https://img.shields.io/badge/Donate-LiberaPay-green.svg)](https://liberapay.com/MBulling/donate)

Powered by [Jetbrains](https://jb.gg/OpenSourceSupport)






### Instance appearance

Super Admins can open **Appearance** to choose a dark theme preset, adjust the page, surface and accent colors, and select or upload a background image. Themes are stored independently in the existing configuration volume. See [theme configuration and operation](docs/themes.md).

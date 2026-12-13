# Gokapi — custom fork

**English** | [Italiano](README-it.md)

[![Custom image build](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml/badge.svg)](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml)
[![Latest release](https://img.shields.io/github/v/release/erathaowl/Gokapi)](https://github.com/erathaowl/Gokapi/releases)
[![GitHub Container Registry](https://img.shields.io/badge/GHCR-gokapi-blue)](https://github.com/erathaowl/Gokapi/pkgs/container/gokapi)

This customized fork of [Forceu/Gokapi](https://github.com/Forceu/Gokapi) is a self-hosted file-sharing server with expiring links, file requests, flexible authentication and encryption, local/S3 storage, a REST API and a browser interface. It adds configurable upload defaults, download previews, mobile clipboard uploads, native TOTP/passkeys, per-user encryption and instance-wide themes.

The fork is independently versioned. The web footer displays the fork version; API and CLI version metadata continue to identify the underlying upstream version. Download the [latest fork release](https://github.com/erathaowl/Gokapi/releases/latest) or pull the [GHCR image](https://github.com/erathaowl/Gokapi/pkgs/container/gokapi).

## Feature comparison

| Capability | Original Gokapi (upstream base) | This fork |
| --- | --- | --- |
| Expiring shares, download limits, file passwords, hotlinks | Yes | Yes |
| Users, roles, permissions, API keys, file requests | Yes | Yes |
| Local/S3 storage, deduplication, SQLite/Redis | Yes | Yes |
| Global encryption levels 0–3, OIDC/header authentication | Yes | Yes |
| Upload defaults (downloads and expiry) | Fixed defaults; explicit upload settings | Configurable environment variables and explicit overrides |
| Public download previews | No dedicated preview feature | Images, text, Markdown, PDF, audio and video |
| Clipboard uploads | Desktop paste for supported content | Desktop paste plus mobile button and native paste fallback |
| Native TOTP and recovery codes | No | Optional per local account, with administrative and offline recovery |
| Native WebAuthn passkeys | No | Passwordless sign-in, autofill, multiple credentials and recovery |
| Per-user encryption policy | Global policy | Inherit, plaintext or strict E2EE on global Level 0/3 |
| Appearance | Custom CSS/JS and favicon | Built-in themes, per-instance editor, custom backgrounds, existing CSS/JS |
| Default root redirect | Upstream repository URL on fresh setup | Local login, with configurable destination and loop protection |
| Docker releases | Upstream Docker Hub builds | Tested AMD64/ARM64 GHCR builds, immutable fork release tags and nightly upstream sync |

Comparison against the [upstream base commit](https://github.com/Forceu/Gokapi/commit/88827deda9637ea1bc0706bf18f8d22343814fce), whose application version is `2.2.5-dev`. It describes the features in [fork v2.8.0](https://github.com/erathaowl/Gokapi/releases/tag/v2.8.0), not a claim about all future upstream versions.

## Quick start

Create `compose.yaml`:

```yaml
services:
  gokapi:
    image: ghcr.io/erathaowl/gokapi:latest
    restart: unless-stopped
    ports:
      - "127.0.0.1:53842:53842"
    volumes:
      - gokapi-config:/app/config
      - gokapi-data:/app/data
    environment:
      TZ: Europe/Rome
      GOKAPI_DEFAULT_DOWNLOADS: "1"
      GOKAPI_DEFAULT_EXPIRY_DAYS: "14"
      GOKAPI_PASSKEY_ENABLED: "true"

volumes:
  gokapi-config:
  gokapi-data:
```

```bash
docker compose up -d
```

Visit http://localhost:53842/setup to complete initial setup. For remote use, terminate TLS at a trusted reverse proxy and configure the public Server URL to match the browser-facing HTTPS URL. Native TOTP needs HTTPS; native passkeys also need a hostname. Do not publish the unencrypted backend.

To pin the exact current release, use `ghcr.io/erathaowl/gokapi:v2.8.0`. Keep both persistent volumes and the database. Read the [upgrade and rollback precautions](docs/fork-deployment.md#upgrading-an-existing-installation) before switching from upstream or an older fork.

## Fork features and settings

### Upload defaults, clipboard and previews

| Environment variable | Default | Description |
| --- | --- | --- |
| `GOKAPI_DEFAULT_DOWNLOADS` | `1` | Default download allowance; `0` means unlimited |
| `GOKAPI_DEFAULT_EXPIRY_DAYS` | `14` | Default lifetime in days; `0` means no expiry |
| `GOKAPI_PASSKEY_ENABLED` | `true` | Enable native passkeys when the authentication mode and public URL support them |

Explicit upload values and saved browser upload preferences take precedence over defaults. The **Paste from clipboard** button handles browser-exposed files, images, text and URLs; native paste is available as a fallback. Download previews count as one download and are limited to 1 MiB for text/Markdown and 128 MiB for supported images/PDF/media. Files requiring client-side decryption are excluded. [Full upload and preview reference](docs/uploads.md).

### Account security

With internal authentication, users can open **Security** to enroll TOTP and multiple discoverable WebAuthn credentials. TOTP requires the current password and an authenticator app; enrollment provides ten single-use recovery codes. Passkeys require user verification and can replace both password and TOTP at sign-in. Password + TOTP remains available. Administrators have permission-scoped recovery; the local operator can run `--reset-totp <username>` or `--reset-passkeys <username>` on a stopped instance. Back up the database and configuration directory together, including `totp.key`. [TOTP reference](docs/totp.md) · [Passkey reference](docs/passkeys.md).

### Per-user encryption

On global Level 0 or Level 3 servers, the Users page supports **Inherit**, **Level 0 - Plain**, and **Level 3 - E2EE**. Strict E2EE rejects plaintext API/CLI uploads and public file requests for that account. Existing files retain their original encryption and links when policies change. Recovery keys are scoped to the account; store them securely outside the browser. The API exposes `EncryptionMode` and `PlaintextUploadsAllowed` and accepts policy changes at `POST /api/user/encryption`. [Policy, permissions, migration and API reference](docs/encryption-policy.md).

### Instance appearance

The Super Admin can open **Appearance** to select Default, Midnight Blue, Forest, Burgundy or Graphite, customize background/surface/accent colors and select a built-in, custom JPEG/PNG or no background. The editor supports preview, save, cancel and reset; changes apply to later page loads without restart. Settings live in `theme.json` next to `config.json`, with custom images under `theme-backgrounds/`. The original appearance remains the default. [Theme parameters, presets and security](docs/themes.md).

### Landing page and branding

Set the instance name with `PublicName` in `config.json` and restart. New installations default `RedirectUrl` to `./login`. Existing custom redirect destinations are preserved; invalid, empty or self-referencing destinations fall back to local login. The fork uses version-aware asset URLs to prevent stale frontend scripts after upgrades. [Configuration and troubleshooting](docs/fork-deployment.md).

## Docker image tags

| Source | Published tags |
| --- | --- |
| Tested master | `latest`, current numeric version (e.g. `2.8.0`), `master`, `dev` |
| First successful publication of a new version | Immutable `vX.Y.Z` and GitHub Release titled `Gokapi X.Y.Z` |
| Feature branch | Sanitized branch name, e.g. `feature-instance-themes` |
| Manual custom tag | Only the requested permitted tag |

The images support Linux AMD64 and ARM64. Existing `vX.Y.Z-fork` tags are preserved for historical releases; new versions omit the suffix. Nightly synchronization imports upstream changes separately, then the release workflow tests the complete fork before publishing. See [release automation](docs/custom-release-automation.md).

## Documentation

Read the [fork documentation index](docs/fork.md) or the [GitHub Wiki](https://github.com/erathaowl/Gokapi/wiki). Italian: [documentation index](docs/fork-it.md) · [Wiki in italiano](https://github.com/erathaowl/Gokapi/wiki/Fork-Guide-it).

- [Deployment, configuration, migration and backup](docs/fork-deployment.md)
- [Upload defaults, clipboard uploads and file previews](docs/uploads.md)
- [Per-user encryption policies and API](docs/encryption-policy.md)
- [Native TOTP, recovery codes and administrator recovery](docs/totp.md)
- [Native WebAuthn passkeys](docs/passkeys.md)
- [Instance appearance and background images](docs/themes.md)
- [Release automation, tags, development and tests](docs/custom-release-automation.md)

The [upstream documentation](https://gokapi.readthedocs.io/en/stable/) remains useful for core features; the fork guides describe extensions and differences. The [OpenAPI specification](openapi.json) includes the fork API.

## Development

Clone this repository and use the Go version specified in [go.mod](go.mod). Run `go generate ./...` before building or testing, because the web assets and version constants are generated. See the [complete CI and build commands](docs/custom-release-automation.md#validation). Upstream API metadata is deliberately independent of the fork release number.

## Screenshots (upstream interface)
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

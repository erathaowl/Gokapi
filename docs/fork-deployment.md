# Deployment, configuration and operations

**English** | [Italiano](fork-deployment-it.md)

## Docker Compose

Use the fork image, not the upstream Docker Hub image. For reproducible deployments pin the immutable release:

```yaml
services:
  gokapi:
    image: ghcr.io/erathaowl/gokapi:v2.8.0
    restart: unless-stopped
    ports:
      - "127.0.0.1:53842:53842"
    volumes:
      - ./config:/app/config
      - ./data:/app/data
      # Optional upstream customization directory:
      # - ./custom:/app/custom:ro
    environment:
      TZ: Europe/Rome
      GOKAPI_DEFAULT_DOWNLOADS: "10"
      GOKAPI_DEFAULT_EXPIRY_DAYS: "30"
      GOKAPI_PASSKEY_ENABLED: "true"
```

```bash
docker compose up -d
```

Open http://localhost:53842/setup on a new installation. Select the storage and authentication modes and the desired global encryption level. Configure the external Server URL to match the public HTTPS address. The backend port is bound locally in this example; if your reverse proxy is another container, connect it via a private Docker network instead. Images are published for linux/amd64 and linux/arm64. The upstream [setup documentation](https://gokapi.readthedocs.io/en/latest/setup.html) describes core setup options, S3, SSL and authentication providers.

## Fork configuration reference

| Setting | Location | Default / values | Effect |
| --- | --- | --- | --- |
| GOKAPI_DEFAULT_DOWNLOADS | Environment | 1; non-negative integer | Default allowance; 0 unlimited |
| GOKAPI_DEFAULT_EXPIRY_DAYS | Environment | 14; non-negative integer | Default expiry in days; 0 no expiry |
| GOKAPI_PASSKEY_ENABLED | Environment | true; boolean | Enable/disable passkey sign-in subject to HTTPS and internal auth |
| PublicName | config.json | Gokapi when empty | Instance label and page titles (existing upstream field) |
| ServerUrl | config.json | Value from setup | Public URL, including HTTPS origin and optional prefix |
| RedirectUrl | config.json | ./login on new fork setups | Root/index redirect destination; existing values preserved |
| Encryption.Level | config.json | Selected in setup: 0, 1, 2, 3 | Global storage/encryption policy |
| Per-user EncryptionMode | Database / Users UI / API | inherit, plain, e2ee | Policy for new uploads; explicit overrides require global Level 0/3 |
| TOTP and passkey credentials | Database / Security UI | Not enrolled initially | Account-specific security settings |
| Theme | theme.json / Appearance UI | Default preset | Global visual settings, see [themes](themes.md) |

The two upload default variables and passkey flag are non-persistent environment settings, read at startup. Negative upload defaults are normalized to their built-in defaults. Set them in Compose, then recreate the container to apply environment changes. No manual database edits are required. The core configuration variables, including `GOKAPI_CONFIG_DIR`, `GOKAPI_CONFIG_FILE`, `GOKAPI_DATA_DIR`, `GOKAPI_TRUSTED_PROXIES`, `GOKAPI_CHUNK_SIZE_MB`, `GOKAPI_MAX_FILESIZE` and `GOKAPI_MAX_MEMORY_UPLOAD`, remain documented in the [advanced reference](https://gokapi.readthedocs.io/en/latest/advanced.html).

```bash
docker compose up -d --force-recreate gokapi
```

## Persistent state and backup

Default Docker paths (adjust for your configuration directory and database backend):

| Path or service | Contents |
| --- | --- |
| /app/config/config.json | Main settings, authentication configuration and encryption configuration |
| /app/config/cloudconfig.yml | Optional S3 credentials/settings |
| /app/config/totp.key | Private 32-byte TOTP encryption key (when created); protect with mode 0600 |
| /app/config/theme.json | Optional instance appearance settings |
| /app/config/theme-backgrounds/ | Uploaded appearance backgrounds |
| /app/data/ | File content for local storage, temporary files, logs and other data |
| SQLite database or Redis | Files, users, API keys, sessions, E2EE metadata, user policies, MFA records |
| S3 bucket (if configured) | Object content |

Back up configuration, database and file storage together with a consistent snapshot. For SQLite, stop the container before copying volumes, or use a consistent SQLite backup method. For Redis, use its supported backup procedure. Keep the TOTP key with the database, and separately back up each account's E2EE recovery key. Back up custom CSS/JS/favicon mounts if used. Do not expose the configuration directory to the web; uploaded theme backgrounds alone are intentionally public.

## Upgrading an existing installation

1. Back up persistent data, database and configuration, and record the current image digest or immutable tag.
2. Keep the existing authentication, database, storage and global encryption configuration. The fork automatically migrates SQLite and Redis schemas; existing users initially inherit the global policy when migrating from a version without overrides.
3. Set the desired fork image tag in Compose and run:

```bash
docker compose pull gokapi
docker compose up -d gokapi
docker compose logs --tail=100 gokapi
```

4. Verify existing login and recovery methods, links, downloads, uploads, E2EE keys and per-account settings. Choose Appearance only if you want to change the default look.

**Rollback:** do not simply start an upstream or older binary against migrated state. Versions without native MFA may ignore enrolled credentials or permit password-only access. Versions predating the per-user encryption schema may not enforce strict E2EE. Restore the matching pre-upgrade snapshot and image if a downgrade is necessary. A global encryption-level reconfiguration is a separate operation: see [encryption policies](encryption-policy.md).

## HTTPS and reverse proxy

Use internal authentication for native [TOTP](totp.md) and [passkeys](passkeys.md). Set the configured public URL to the exact HTTPS URL used by browsers. For example, `https://files.example.org/` or `https://example.org/share/` when the proxy strips the `/share` prefix. Passkey origin includes scheme, host and non-default port, while RP ID is the hostname. Do not derive the trusted origin from incoming headers. Follow the upstream trusted proxy guidance and keep the backend private. OIDC and trusted-header authentication remain external-provider responsibilities. With authentication disabled, the reverse proxy must protect admin and API-related paths; Appearance editing is disabled.

Proxy examples and TLS configuration depend on your network. See [upstream setup and reverse-proxy requirements](https://gokapi.readthedocs.io/en/latest/setup.html). Object-storage previews require CORS for the browser to retrieve file bytes.

## Instance identity and redirects

For distinguishing two running instances, change only `PublicName` in the main configuration and restart, or change the theme from Appearance without a restart.

```json
{
  "PublicName": "Private Share",
  "RedirectUrl": "./login"
}
```

This is a fragment to merge into the existing configuration, not a complete config.json. The public name is branding; changing it does not rename accounts or change the public origin. Keep the rest of the configuration intact.

The fork serves both `/` and `/index` through the landing redirect handler. `/index.html` redirects to the index. Empty/invalid targets and destinations that would loop back to the same landing page fall back to login. External HTTP(S) destinations remain supported. A relative `./login` preserves reverse-proxy prefixes. Fresh setup uses it by default; upgrades keep previously configured destinations, including a historical redirect to the upstream repository.

```bash
curl -I https://files.example.org/
docker compose exec -T gokapi cat /app/config/config.json | jq '{PublicName, RedirectUrl, ServerUrl}'
docker compose restart gokapi
```

If changing the super-admin login name, use the supported reconfiguration flow rather than editing only `Authentication.Username`: account names are stored in the database. Check that the destination name is unused and back up first. Reconfiguration revokes sessions and can have additional effects when encryption settings are changed.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Root opens upstream GitHub | Existing RedirectUrl; set ./login and restart |
| Passkey management returns Method Not Allowed | Upgrade to at least 2.7.2; clear stale frontend/proxy cache and use the canonical /account/security GET page |
| Passkey button missing | Internal authentication, exact HTTPS ServerUrl with hostname, GOKAPI_PASSKEY_ENABLED and compatible browser |
| TOTP unavailable | Internal authentication and HTTPS ServerUrl; check system time and persistent key |
| Cannot upload plaintext or use file request | Check the account's encryption policy and API configuration response |
| Preview missing | Supported MIME/extension, size, encryption type and S3 CORS |
| Theme reverts | Persistent config mount, valid theme.json, image availability and write permissions |
| Theme changes not visible | Reload page, verify /theme.css is not cached by proxy, check custom CSS overrides |

Since 2.7.2, generated frontend asset versions incorporate both upstream version and FORK_VERSION. The immutable release image is recommended for consistent cache behavior. Theme CSS uses no-store; uploaded image URLs use content hashes. See [release automation](custom-release-automation.md) for version semantics.

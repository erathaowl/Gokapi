# Native passkeys

**English** | [Italiano](passkeys-it.md)

Passkeys are available to existing local accounts when the configured public Server URL uses HTTPS and a DNS hostname. OAuth2/OIDC, trusted-header and disabled authentication are unchanged. Passkeys are enabled by default; set `GOKAPI_PASSKEY_ENABLED=false` to disable their use without deleting registrations. A passkey-derived session is invalid when the feature is disabled or the configured public origin changes. On startup, a change to the effective origin revokes all local sessions and temporary API tokens for affected accounts, so previously invalidated sessions cannot reappear when the setting is restored.

## Enrollment and login

1. Sign in and open **Security**.
2. Select **Add passkey**, enter a label, your current password and a TOTP or unused recovery code if enabled.
3. Follow the browser's prompt to create a discoverable credential with user verification (device PIN, biometric or equivalent).
4. Register another passkey if desired. Up to 20 credentials can be stored per account.

On the login page select **Sign in with passkey**, or use passkey autofill in supported browsers. You do not need to type a username. The browser may offer a nearby phone and display a QR code; Gokapi does not create that QR code. The browser and authenticator handle proximity and hybrid transport. Support depends on browser, OS, authenticator and Bluetooth availability.

A verified passkey replaces both the password and TOTP for that login. Password authentication remains available and still requires TOTP if enrolled. A forced password reset blocks passkey login until completed. Passkey registration, removal and administrative reset revoke existing local sessions and temporary API tokens; permanent API keys and public file shares are unchanged. Rename changes only the label. TOTP changes also revoke passkey sessions.

## Reverse proxies and domain changes

Set the public Server URL to the exact HTTPS URL used by browsers. Gokapi derives the RP ID from its hostname and the allowed origin from its scheme, hostname and port, never from untrusted forwarded headers. A path prefix does not affect the RP ID. Credentials registered for a different hostname cannot be used; sign in with the password and TOTP, remove old credentials and enroll on the new hostname. Do not expose the unencrypted backend.

## Recovery

An admin with Manage Users permission may reset a regular user's passkeys; only the Super Admin may reset another administrator. Nobody can reset the Super Admin from the web UI. The actor must reauthenticate using the password and TOTP if configured. If no passkey is available, use the existing password and TOTP/recovery-code flow.

For local operator recovery, stop the serving instance and run the same image and mounts:

```bash
docker compose stop gokapi
docker compose run --rm gokapi --reset-passkeys admin
docker compose up -d gokapi
```

The command removes the target account's passkeys and revokes sessions and temporary API tokens. Password and TOTP remain unchanged. Back up the database and configuration directory together (including `totp.key` for enrolled TOTP accounts). Private passkey keys stay on authenticators. Public credentials, counters and user handles share the fork-specific atomic authentication record in SQLite or Redis; database migration preserves them.

Challenges expire after five minutes, are browser-bound and single-use. The current design assumes a single serving process. Server restart discards pending challenges. Older fork images do not enforce passkey-related session state and may overwrite new credential fields: do not downgrade after enrollment without a tested backup/restore procedure.

## Configuration and troubleshooting

| Setting | Default | Requirements |
| --- | --- | --- |
| GOKAPI_PASSKEY_ENABLED | true | Set false in the process environment to disable passkey sign-in; recreate/restart the service after changing it. |
| Authentication.Method | Selected at setup | Internal authentication only |
| ServerUrl | Public URL selected at setup | HTTPS with a hostname (not an IP address), no trailing-dot hostname, credentials, query or fragment |

Use a trusted HTTPS certificate and the exact public URL. A missing passkey button can indicate an unsupported browser, disabled feature, invalid URL or non-internal authentication. The RP ID is the hostname; changing only PublicName does not change it. After a successful passkey management action, the browser navigates to the canonical Account Security page. Upgrade to 2.7.2 or newer and reload if stale cached scripts still produce Method Not Allowed after TOTP confirmation.

For broader operational guidance see [deployment](fork-deployment.md) and [TOTP](totp.md).

# Per-user encryption policies

**English** | [Italiano](encryption-policy-it.md)

Since fork 2.7.0, a single instance can host plaintext and strict end-to-end encrypted accounts together.

## Global encryption and account policies

| Global Encryption.Level | Inherit | Explicit Plain | Explicit E2EE |
| --- | --- | --- | --- |
| 0 — no encryption | Server default (plaintext browser uploads) | Supported | Supported |
| 1 — server-side encryption | Server default | Not supported | Not supported |
| 2 — server-side encryption | Server default | Not supported | Not supported |
| 3 — end-to-end encryption | E2EE browser uploads; legacy upload behavior for inherited accounts | Supported | Supported |

Global Levels 1/2 retain the upstream server-side encryption behavior. See the [upstream setup reference](https://gokapi.readthedocs.io/en/latest/setup.html) for the distinction between those global encryption modes.

| Users UI | API value | Stored enum | Effect on new uploads |
| --- | --- | --- | --- |
| Inherit | inherit | 0 | Existing global policy and legacy API behavior |
| Level 0 - Plain | plain | 1 | Plaintext only |
| Level 3 - E2EE | e2ee | 2 | Require browser-side end-to-end encryption; reject plaintext |

Stored enum values are internal database representation, not global encryption-level numbers. Use the UI or API, not direct database edits.

## Configure two accounts

1. Use global Level 0 or Level 3 for the instance.
2. Sign in as Super Admin and open **Users**.
3. Select **Level 0 - Plain** for the plaintext account and **Level 3 - E2EE** for the encrypted account.
4. Sign in to the encrypted account and complete E2EE initialization if prompted. Save its recovery key securely outside the browser.
5. Verify the effective configuration and perform test uploads/downloads for both accounts.

The Super Admin may change any account, including their own. An administrator with Manage Users permission may change regular accounts only; they cannot change another administrator or the Super Admin. Changes are logged and apply immediately to new uploads. Existing file content, links and historical recovery keys remain intact.

## Upload and file-operation enforcement

| Operation | Explicit Plain | Explicit E2EE |
| --- | --- | --- |
| Browser upload | Plaintext | E2EE after initialization |
| Ordinary API/CLI plaintext upload | Allowed with proper key permission | Rejected |
| Public file requests | Allowed with proper permissions | Creation/upload blocked; existing requests retained |
| New file assignment/ownership changes | Plaintext only | Must match policy and existing E2EE operation restrictions |

An existing public file request can accept uploads again if its owner returns to a policy permitting plaintext. Inherited accounts retain upstream legacy API behavior: on a global Level 3 server the public file-request path can still upload without E2EE. Select explicit E2EE to require it. The server checks policy at upload and completion, scopes temporary chunk IDs and processing status to account/request/encryption mode, and rejects completion if the policy or request ownership changed.

Existing E2EE files cannot be previewed, transferred to another owner, replaced, duplicated or downloaded as ZIP through the ordinary server-side operations. Plain accounts can still access their own historical E2EE files after unlocking. Keep the complete URL including the fragment when sharing E2EE files. The server validates declared mode and browser session constraints; it cannot prove the cryptographic authenticity of arbitrary client-encrypted bytes without the client key. Use HTTPS and trust the delivered application JavaScript. The E2EE design has not been independently audited.

## API reference

Read effective configuration with an API key that has Upload permission:

```bash
curl -H "apikey: $GOKAPI_API_KEY" \
  https://files.example.org/api/info/config
```

Example response for an explicit E2EE user (the size limits depend on server configuration):

```json
{
  "MaxFilesize": 102400,
  "MaxChunksize": 45,
  "EndToEndEncryptionEnabled": true,
  "EncryptionMode": "e2ee",
  "PlaintextUploadsAllowed": false
}
```

`EncryptionMode` is the configured account policy, `EndToEndEncryptionEnabled` reports the effective browser mode and `PlaintextUploadsAllowed` reports whether a plaintext upload is permitted. For inherited accounts, the legacy API behavior can differ from the effective browser encryption flag.

Change policy using a key with Manage Users permission belonging to an authorized administrator:

```bash
curl -X POST https://files.example.org/api/user/encryption \
  -H "apikey: $GOKAPI_ADMIN_API_KEY" \
  -H 'userid: 7' \
  -H 'encryptionMode: e2ee'
```

Required headers are `userid` (target numeric ID) and `encryptionMode` (`inherit`, `plain`, `e2ee`). The response returns the updated user JSON (the inherited zero-value encryptionMode may be omitted in user JSON). Invalid policy/global mode is rejected; unauthorized requests return an error. Strict E2EE uses the authenticated browser's temporary token/account context for protected E2EE and chunk completion operations, not a permanent plaintext upload key. See the [OpenAPI specification](../openapi.json).

## Keys, migration and backup

Each account has independent E2EE metadata and recovery key. Browser local storage uses `gokapi:e2e:<user-id>`; the legacy `e2ekey` value is migrated only after successful validation of that account's metadata. A missing or incorrect key never automatically regenerates an existing E2EE key. Use the E2EE setup/unlock flow for historical encrypted files even after switching to plaintext. Keep recovery keys securely outside browser storage; losing a key can make encrypted content inaccessible.

SQLite schema 17 and Redis schema 9 store policies and preserve prior data on upgrade. Existing accounts default to Inherit. Back up the database, configuration, file storage and E2EE recovery keys before upgrading or reconfiguring.

Switching global Level 0/3 preserves existing files and E2EE keys, with explicit account policies remaining in force. Before selecting global server-side encryption Level 1/2, return all accounts to Inherit. Changing server-side encryption can expire server-encrypted files. A deliberate global E2EE reset affects inherited accounts, expiring their encrypted files, while explicit user policies/keys are preserved. Reconfiguration may revoke sessions. Restore a matching pre-upgrade backup before downgrading.

See [deployment and rollback](fork-deployment.md) and [user policy code](../internal/encryption/UserPolicy.go).

# Gokapi - fork personalizzato

[English](README.md) | **Italiano**

[![Custom image build](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml/badge.svg)](https://github.com/erathaowl/Gokapi/actions/workflows/custom-release.yml)
[![Latest release](https://img.shields.io/github/v/release/erathaowl/Gokapi)](https://github.com/erathaowl/Gokapi/releases)
[![GitHub Container Registry](https://img.shields.io/badge/GHCR-gokapi-blue)](https://github.com/erathaowl/Gokapi/pkgs/container/gokapi)

Questo fork personalizzato di [Forceu/Gokapi](https://github.com/Forceu/Gokapi) è un server self-hosted per la condivisione di file con link a scadenza, richieste di file, autenticazione e cifratura flessibili, storage locale/S3, API REST e interfaccia web. Aggiunge valori predefiniti degli upload configurabili, anteprime dei download, upload dagli appunti su mobile, TOTP e passkey native, cifratura per utente e temi per istanza.

Il fork usa una numerazione indipendente. Il footer web mostra la versione del fork; i metadati di versione delle API e della CLI continuano a identificare la versione upstream sottostante. Scarica l'[ultima release del fork](https://github.com/erathaowl/Gokapi/releases/latest) oppure usa l'[immagine GHCR](https://github.com/erathaowl/Gokapi/pkgs/container/gokapi).

## Confronto delle funzionalità

| Funzionalità | Gokapi originale (base upstream) | Questo fork |
| --- | --- | --- |
| Condivisioni con scadenza, limiti di download, password dei file, hotlink | Sì | Sì |
| Utenti, ruoli, permessi, chiavi API, richieste di file | Sì | Sì |
| Storage locale/S3, deduplicazione, SQLite/Redis | Sì | Sì |
| Cifratura globale ai livelli 0–3, autenticazione OIDC/tramite header | Sì | Sì |
| Valori predefiniti per upload (download e scadenza) | Valori fissi; impostazioni esplicite | Variabili d'ambiente configurabili e valori espliciti |
| Anteprime nella pagina pubblica di download | Nessuna funzionalità dedicata | Immagini, testo, Markdown, PDF, audio e video |
| Upload dagli appunti | Incolla da desktop per i contenuti supportati | Incolla da desktop, pulsante mobile e campo di incolla nativo alternativo |
| TOTP nativo e codici di recupero | No | Facoltativo per account locale, con recupero amministrativo e offline |
| Passkey WebAuthn native | No | Accesso senza password, compilazione automatica, credenziali multiple e recupero |
| Policy di cifratura per utente | Policy globale | Ereditata, in chiaro o E2EE obbligatoria con livello globale 0/3 |
| Aspetto grafico | CSS/JS e favicon personalizzati | Temi integrati, editor per istanza, sfondi personalizzati, CSS/JS esistenti |
| Redirect predefinito della root | URL del repository upstream nelle nuove installazioni | Login locale, destinazione configurabile e protezione dai loop |
| Release Docker | Build upstream su Docker Hub | Build GHCR AMD64/ARM64 testate, tag di release immutabili e sincronizzazione upstream notturna |

Il confronto si riferisce al [commit upstream di base](https://github.com/Forceu/Gokapi/commit/88827deda9637ea1bc0706bf18f8d22343814fce), la cui versione applicativa è `2.2.5-dev`. Descrive le funzionalità del [fork v2.8.0](https://github.com/erathaowl/Gokapi/releases/tag/v2.8.0); le future versioni upstream potrebbero differire.

## Installazione rapida

Crea `compose.yaml`:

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

Apri http://localhost:53842/setup per completare la configurazione iniziale. Per l'accesso remoto, termina TLS su un reverse proxy fidato e imposta il Server URL pubblico in modo che corrisponda all'indirizzo HTTPS usato dal browser. Il TOTP nativo richiede HTTPS; le passkey native richiedono anche un hostname. Mantieni privato il backend non cifrato.

Per fissare la release corrente esatta, usa `ghcr.io/erathaowl/gokapi:v2.8.0`. Conserva entrambi i volumi persistenti e il database. Leggi le [precauzioni per aggiornamento e rollback](docs/fork-deployment-it.md#aggiornamento-di-uninstallazione-esistente) prima di passare dalla versione upstream o da un fork precedente.

## Funzionalità e impostazioni del fork

### Valori predefiniti degli upload, appunti e anteprime

| Variabile d'ambiente | Default | Descrizione |
| --- | --- | --- |
| `GOKAPI_DEFAULT_DOWNLOADS` | `1` | Numero di download consentiti per default; `0` significa illimitati |
| `GOKAPI_DEFAULT_EXPIRY_DAYS` | `14` | Durata predefinita in giorni; `0` significa nessuna scadenza |
| `GOKAPI_PASSKEY_ENABLED` | `true` | Abilita le passkey native quando la modalità di autenticazione e l'URL pubblico le supportano |

I valori espliciti e le preferenze di upload salvate nel browser hanno precedenza sui default. Il pulsante **Paste from clipboard** gestisce file, immagini, testo e URL resi disponibili dal browser; l'incolla nativo è disponibile come alternativa. Le anteprime dei download consumano un download e hanno limiti di 1 MiB per testo/Markdown e 128 MiB per immagini/PDF/media supportati. Sono esclusi i file che richiedono decifratura lato client. [Riferimento completo su upload e anteprime](docs/uploads-it.md).

### Sicurezza degli account

Con autenticazione interna, gli utenti possono aprire **Security** per registrare il TOTP e più credenziali WebAuthn discoverable. Il TOTP richiede la password corrente e un'app di autenticazione; la registrazione fornisce dieci codici di recupero monouso. Le passkey richiedono la verifica dell'utente e possono sostituire password e TOTP all'accesso. L'accesso con password e TOTP resta disponibile. Gli amministratori possono eseguire il recupero nei limiti dei loro permessi; l'operatore locale può usare `--reset-totp <username>` o `--reset-passkeys <username>` su un'istanza arrestata. Esegui il backup congiunto del database e della directory di configurazione, incluso `totp.key`. [Riferimento TOTP](docs/totp-it.md) · [Riferimento passkey](docs/passkeys-it.md).

### Cifratura per utente

Sui server con livello globale 0 o 3, la pagina Users supporta **Inherit**, **Level 0 - Plain** e **Level 3 - E2EE**. La modalità E2EE obbligatoria rifiuta gli upload in chiaro da API/CLI e le richieste pubbliche di file per l'account. I file esistenti mantengono cifratura e link originali quando la policy cambia. Le chiavi di recupero appartengono ai singoli account; conservale in sicurezza fuori dal browser. L'API espone `EncryptionMode` e `PlaintextUploadsAllowed` e accetta le modifiche della policy tramite `POST /api/user/encryption`. [Riferimento su policy, permessi, migrazione e API](docs/encryption-policy-it.md).

### Aspetto dell'istanza

Il Super Admin può aprire **Appearance** per scegliere Default, Midnight Blue, Forest, Burgundy o Graphite, personalizzare colori di sfondo, superfici e accenti e selezionare uno sfondo integrato, un JPEG/PNG personalizzato o uno sfondo senza immagine. L'editor supporta anteprima, salvataggio, annullamento e ripristino; le modifiche valgono dal caricamento successivo della pagina, senza riavvio. Le impostazioni risiedono in `theme.json` accanto a `config.json`, con le immagini personalizzate in `theme-backgrounds/`. L'aspetto originale resta quello predefinito. [Parametri, preset e sicurezza dei temi](docs/themes-it.md).

### Pagina iniziale e identità grafica

Imposta il nome dell'istanza con `PublicName` in `config.json` e riavvia. Nelle nuove installazioni `RedirectUrl` è preimpostato a `./login`. Le destinazioni personalizzate già configurate vengono conservate; quelle vuote, non valide o autoreferenziali portano al login locale. Il fork usa URL degli asset legati alla versione per evitare script frontend obsoleti dopo gli aggiornamenti. [Configurazione e risoluzione dei problemi](docs/fork-deployment-it.md).

## Tag delle immagini Docker

| Origine | Tag pubblicati |
| --- | --- |
| Master testato | `latest`, versione numerica corrente (es. `2.8.0`), `master`, `dev` |
| Prima pubblicazione riuscita di una nuova versione | `vX.Y.Z` immutabile e GitHub Release intitolata `Gokapi X.Y.Z` |
| Branch di sviluppo | Nome del branch normalizzato, es. `feature-instance-themes` |
| Tag personalizzato manuale | Solo il tag richiesto, se consentito |

Le immagini supportano Linux AMD64 e ARM64. I tag `vX.Y.Z-fork` esistenti vengono conservati per le release storiche; le nuove versioni omettono il suffisso. La sincronizzazione notturna importa separatamente gli aggiornamenti upstream, quindi il workflow di release testa l'intero fork prima di pubblicarlo. Vedi [automazione delle release](docs/custom-release-automation-it.md).

## Documentazione

Consulta l'[indice della documentazione del fork](docs/fork-it.md) o la [sezione italiana della GitHub Wiki](https://github.com/erathaowl/Gokapi/wiki/Fork-Guide-it).

- [Distribuzione, configurazione, migrazione e backup](docs/fork-deployment-it.md)
- [Valori predefiniti degli upload, appunti e anteprime](docs/uploads-it.md)
- [Policy di cifratura per utente e API](docs/encryption-policy-it.md)
- [TOTP nativo, codici di recupero e ripristino amministrativo](docs/totp-it.md)
- [Passkey WebAuthn native](docs/passkeys-it.md)
- [Aspetto dell'istanza e immagini di sfondo](docs/themes-it.md)
- [Automazione delle release, tag, sviluppo e test](docs/custom-release-automation-it.md)

La [documentazione upstream](https://gokapi.readthedocs.io/en/stable/) (in inglese) resta il riferimento per le funzionalità di base; le guide del fork descrivono estensioni e differenze. La [specifica OpenAPI](openapi.json) include le API del fork.

## Sviluppo

Clona questo repository e usa la versione Go indicata in [go.mod](go.mod). Esegui `go generate ./...` prima della build o dei test, poiché gli asset web e le costanti di versione vengono generati. Consulta i [comandi completi di CI e build](docs/custom-release-automation-it.md#validazione). I metadati di versione delle API upstream sono volutamente indipendenti dalla numerazione delle release del fork.

## Schermate (interfaccia upstream)
**Menu principale**

<a href="https://github.com/user-attachments/assets/d805a88b-dc74-4c39-bed6-ec31b9c3e17f" target="_blank">
  <img width="300" alt="image" src="https://github.com/user-attachments/assets/d805a88b-dc74-4c39-bed6-ec31b9c3e17f" />

</a>

**Richieste di file**

<a href="https://github.com/user-attachments/assets/a6565cf8-bd2d-4027-a150-673aa93d4502" target="_blank">
 <img width="300"  alt="image" src="https://github.com/user-attachments/assets/a6565cf8-bd2d-4027-a150-673aa93d4502" />
</a>



**Panoramica utenti**

<a href="https://github.com/user-attachments/assets/cbc738e4-75ae-4647-8178-da735f74a86f" target="_blank">
  <img width="300" alt="image" src="https://github.com/user-attachments/assets/cbc738e4-75ae-4647-8178-da735f74a86f" />
</a>


**Panoramica API**

<a href="https://github.com/user-attachments/assets/c480af8e-772c-4f8b-9f0e-28c8aceb9b49" target="_blank">
  <img width="300" alt="image" src="https://github.com/user-attachments/assets/c480af8e-772c-4f8b-9f0e-28c8aceb9b49" />
</a>

**Panoramica stato**

<a href="https://github.com/user-attachments/assets/70d5ab07-e60f-48d5-8739-fa038129e5ae" target="_blank">
<img width="300" alt="image" src="https://github.com/user-attachments/assets/70d5ab07-e60f-48d5-8739-fa038129e5ae" />
</a>


**Link di download**

<a href="https://github.com/user-attachments/assets/fd9c032b-733d-4657-9f42-f751b2634e02" target="_blank">
  <img width="300" alt="image" src="https://github.com/user-attachments/assets/fd9c032b-733d-4657-9f42-f751b2634e02" />

</a>

---

## Licenza

Il progetto è distribuito con licenza AGPL3; vedi [LICENSE.md](LICENSE.md) per i dettagli.

## Contributori
<a href="https://github.com/forceu/gokapi/graphs/contributors">
  <img src="https://contributors-img.web.app/image?repo=forceu/gokapi" />
</a>



## Donazioni

Come per tutto il software libero, il contributo collettivo conta più delle risorse economiche. L'autore originale apprezza ogni pull request e segnalazione di bug. Chi desidera contribuire economicamente può usare i link qui sotto. Ogni aiuto è apprezzato.

[![paypal](https://img.shields.io/badge/Donate-PayPal-green.svg)](https://www.paypal.com/cgi-bin/webscr?cmd=_donations&business=donate@bulling.mobi&lc=US&item_name=BarcodeBuddy&no_note=0&cn=&currency_code=EUR&bn=PP-DonationsBF:btn_donateCC_LG.gif:NonHosted) [![LiberaPay](https://img.shields.io/badge/Donate-LiberaPay-green.svg)](https://liberapay.com/MBulling/donate)

Supportato da [Jetbrains](https://jb.gg/OpenSourceSupport)

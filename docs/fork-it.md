# Documentazione del fork Gokapi

[English](fork.md) | **Italiano**

Questa guida descrive tutte le funzionalità specifiche del fork fino alla release [v2.8.1](https://github.com/erathaowl/Gokapi/releases/tag/v2.8.1). La base upstream è [Forceu/Gokapi al commit 0ff1dd9666cd7cc725ca7bb10162cdccee8cddfc](https://github.com/Forceu/Gokapi/commit/0ff1dd9666cd7cc725ca7bb10162cdccee8cddfc) (versione applicativa 2.2.5-dev). Per le funzionalità comuni come configurazione iniziale, condivisione di file, storage, utenti, ruoli e API REST, consulta la [documentazione upstream in inglese](https://gokapi.readthedocs.io/en/stable/) insieme alle guide specifiche del fork.

## Guide

- [Distribuzione, configurazione, migrazione e backup](fork-deployment-it.md)
- [Valori predefiniti degli upload, appunti e anteprime](uploads-it.md)
- [Policy di cifratura per utente e API](encryption-policy-it.md)
- [TOTP nativo, codici di recupero e ripristino amministrativo](totp-it.md)
- [Passkey WebAuthn native](passkeys-it.md)
- [Aspetto dell'istanza e immagini di sfondo](themes-it.md)
- [Automazione delle release, tag, sviluppo e test](custom-release-automation-it.md)

- [Manutenzione della documentazione](README-it.md)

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

Il confronto si riferisce al [commit upstream di base](https://github.com/Forceu/Gokapi/commit/0ff1dd9666cd7cc725ca7bb10162cdccee8cddfc), la cui versione applicativa è `2.2.5-dev`. Descrive le funzionalità del [fork v2.8.1](https://github.com/erathaowl/Gokapi/releases/tag/v2.8.1); le future versioni upstream potrebbero differire.

## Compatibilità e storico delle modifiche

| Versione del fork | Modifiche |
| --- | --- |
| 2.3.0 e precedenti | Default degli upload configurabili; build automatiche con patch; anteprime pubbliche dei download con limiti |
| 2.4.0 | TOTP nativo per account, codici di recupero, stato di sicurezza persistente, recupero offline; build complete del fork per branch |
| 2.4.1 | Protezione dai loop di redirect root/index; correzione del ciclo di vita del server di setup |
| 2.4.2 | Versione del fork e link al repository nel footer |
| 2.5.0 | Passkey WebAuthn discoverable, compilazione automatica, gestione credenziali, recupero e test browser |
| 2.6.0 | Upload dagli appunti su mobile e fallback di incolla nativo sulle pagine di upload amministrative e pubbliche |
| 2.7.0 | Policy di cifratura per utente, chiavi di recupero E2EE per account, chunk e stato di upload isolati, applicazione delle policy, correzioni dello streaming |
| 2.7.1 | Redirect alla pagina Account Security canonica dopo le operazioni sulle passkey (inclusa la conferma TOTP) |
| 2.7.2 | Login locale predefinito nelle nuove installazioni; invalidazione della cache degli asset frontend versionati in base alla versione del fork |
| 2.8.0 | Temi per istanza, upload degli sfondi e anteprima live; sincronizzazione fra sostituzione file e pulizia dei file scaduti; nomi delle release senza suffisso fork |
| 2.8.1 | Per eliminare un utente con file caricati serve `PERM_DELETE`, anche se si conservano i file. |

Le [release GitHub](https://github.com/erathaowl/Gokapi/releases) e il [confronto con upstream](https://github.com/erathaowl/Gokapi/compare/Forceu:master...erathaowl:master) forniscono lo storico del sorgente. Il progetto upstream mantiene una numerazione e un percorso di sviluppo propri.

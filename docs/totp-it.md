# Autenticazione TOTP nativa

[English](totp.md) | **Italiano**

Il TOTP è facoltativo per ciascun account ed è disponibile solo per l'autenticazione interna di Gokapi con nome utente e password quando il Server URL pubblico configurato usa HTTPS. L'autenticazione OAuth2/OIDC e tramite header fidati resta a carico del provider di identità esterno. I link pubblici ai file e le chiavi API permanenti restano invariati.

## Attivazione e utilizzo

1. Accedi e apri Security.
2. Inserisci la password corrente e seleziona Enable TOTP.
3. Scansiona il QR code o inserisci il segreto visualizzato in un'app di autenticazione. Le impostazioni sono SHA1, sei cifre e un periodo di 30 secondi.
4. Conferma un codice valido. La registrazione scade dopo cinque minuti e l'MFA viene attivata solo dopo la conferma.
5. Copia o scarica i dieci codici di recupero. Conservali offline o in un gestore di password fidato.

Ogni successivo accesso con password richiede un codice dell'app di autenticazione oppure un codice di recupero inutilizzato. Una passkey registrata con verifica dell'utente offre un percorso di accesso alternativo; vedi [passkey native](passkeys-it.md). Ogni codice viene accettato al massimo una volta per intervallo temporale, con tolleranza di un intervallo per la differenza di orario. Il server limita i tentativi per account e IP; le challenge in attesa scadono dopo cinque minuti o cinque tentativi. Mantieni sincronizzato l'orologio di sistema tramite NTP.

Usa Security per rigenerare i codici di recupero o disabilitare l'MFA. Entrambe le operazioni richiedono la password e un fattore valido. La rigenerazione invalida tutti i codici di recupero precedenti. Le modifiche revocano le sessioni precedenti e le chiavi API temporanee; dopo una modifica self-service riuscita viene emessa una nuova sessione. Le chiavi API persistenti restano credenziali indipendenti.

## Recupero amministrativo e locale

Un amministratore con il permesso Manage Users può ripristinare il TOTP di un utente ordinario dopo una nuova autenticazione; soltanto il Super Admin può ripristinare il TOTP di un altro amministratore. Il ripristino del Super Admin non è disponibile dalla UI web. Il reset della password non disabilita il TOTP.

Se perdi sia l'app di autenticazione sia i codici di recupero, arresta il server ed esegui il comando di recupero locale con accesso alla stessa configurazione persistente e allo stesso database:

```bash
gokapi --reset-totp admin
```

Per un servizio Docker Compose chiamato gokapi, arresta l'istanza in esecuzione e usa la stessa immagine e gli stessi mount:

```bash
docker compose stop gokapi
docker compose run --rm gokapi --reset-totp admin
docker compose up -d gokapi
```

Se il servizio sovrascrive l'entrypoint o il comando, invoca direttamente /app/gokapi nel container di recupero. Esegui il comando con lo stesso utente del container e la stessa directory di configurazione. Il comando, riservato all'operatore, rimuove il fattore, invalida sessioni e token API temporanei e registra il reset nei log. La password resta invariata.

## Backup e migrazione

Il segreto è cifrato con AES-256-GCM tramite una chiave casuale persistente di 32 byte, salvata come totp.key nella directory di configurazione di Gokapi, con permessi 0600. Il database contiene i record MFA privati e gli hash dei codici di recupero, indipendentemente dai numeri di versione dello schema upstream. Sia SQLite sia Redis supportano il consumo atomico dei codici. Il comando di migrazione del database conserva i record MFA; durante il trasferimento di un'installazione copia la chiave insieme al database.

Esegui il backup congiunto della chiave e del database; mantieni privata la directory di configurazione. L'avvio fallisce se le credenziali registrate non possono essere decifrate. Se la chiave viene persa definitivamente, occorre un reset offline per ogni account interessato. Il comportamento fail-closed è intenzionale.

## Distribuzione e rollback

Usa HTTPS sul reverse proxy pubblico e configura il Server URL di Gokapi affinché corrisponda. Mantieni privata la porta del backend non cifrato. I cookie delle challenge MFA in attesa e del CSRF sono Secure e HttpOnly; il cookie della sessione di autenticazione è Secure con Server URL HTTPS.

Le challenge in attesa e i limitatori di frequenza usano stato locale al processo, coerentemente con l'architettura di autenticazione esistente di Gokapi. Usa un singolo processo server; il riavvio invalida le challenge in attesa. La verifica MFA su SQLite/Redis è atomica anche quando arrivano richieste concorrenti.

Evita il rollback a un binario o un'immagine Gokapi precedente e priva di TOTP mentre sono presenti account registrati. Tali binari ignorano i record MFA indipendenti e possono consentire l'accesso con la sola password. Usa tag di release testati del fork dalla versione 2.4.0 in poi e conserva la chiave persistente.

## Riferimento delle configurazioni

Il TOTP si registra per account; non esiste una variabile d'ambiente separata per abilitare globalmente la registrazione o impostare l'algoritmo. Sono richiesti autenticazione interna e ServerUrl pubblico HTTPS. Algoritmo, numero di cifre, intervallo, tolleranza temporale, numero di codici di recupero e durata delle challenge in attesa sono fissi nell'implementazione, come descritto sopra. Mantieni scrivibile la directory di configurazione persistente durante la creazione di totp.key e assicurati che successivamente il processo server possa leggerla. Le modifiche alla sicurezza dell'account usano la sessione protetta e il meccanismo CSRF esistenti. Vedi [distribuzione e backup](fork-deployment-it.md).

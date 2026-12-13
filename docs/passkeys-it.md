# Passkey native

[English](passkeys.md) | **Italiano**

Le passkey sono disponibili per gli account locali esistenti quando il Server URL pubblico configurato usa HTTPS e un hostname DNS. OAuth2/OIDC, autenticazione tramite header fidati e autenticazione disabilitata restano invariati. Le passkey sono abilitate per default; imposta `GOKAPI_PASSKEY_ENABLED=false` per disabilitarne l'utilizzo senza eliminare le registrazioni. Una sessione derivata da passkey diventa invalida quando la funzionalità è disabilitata o cambia l'origine pubblica configurata. All'avvio, una modifica dell'origine effettiva revoca tutte le sessioni locali e i token API temporanei degli account interessati, impedendo alle sessioni già invalidate di tornare valide quando l'impostazione viene ripristinata.

## Registrazione e accesso

1. Accedi e apri **Security**.
2. Seleziona **Add passkey**, inserisci un'etichetta, la password corrente e, se il TOTP è attivo, un codice TOTP o un codice di recupero inutilizzato.
3. Segui la richiesta del browser per creare una credenziale discoverable con verifica dell'utente (PIN del dispositivo, biometria o equivalente).
4. Registra altre passkey se lo desideri. Ogni account può conservare fino a 20 credenziali.

Nella pagina di login seleziona **Sign in with passkey**, oppure usa la compilazione automatica delle passkey nei browser supportati. Non occorre digitare il nome utente. Il browser può proporre un telefono vicino e visualizzare un QR code, generato dal browser anziché da Gokapi. Il browser e l'autenticatore gestiscono la prossimità e il trasporto ibrido. Il supporto dipende da browser, sistema operativo, autenticatore e disponibilità del Bluetooth.

Una passkey verificata sostituisce sia la password sia il TOTP per quell'accesso. L'autenticazione con password resta disponibile e continua a richiedere il TOTP se registrato. Un reset forzato della password blocca l'accesso tramite passkey fino al suo completamento. Registrazione, rimozione e reset amministrativo delle passkey revocano le sessioni locali esistenti e i token API temporanei; le chiavi API permanenti e le condivisioni pubbliche dei file restano invariate. La rinomina modifica soltanto l'etichetta. Le modifiche del TOTP revocano anche le sessioni tramite passkey.

## Reverse proxy e modifiche del dominio

Imposta il Server URL pubblico esattamente all'URL HTTPS usato dai browser. Gokapi ricava l'RP ID dall'hostname e l'origine consentita da schema, hostname e porta, senza affidarsi a header inoltrati non fidati. Un prefisso nel percorso non influenza l'RP ID. Le credenziali registrate per un hostname differente non possono essere utilizzate; accedi con password e TOTP, rimuovi le vecchie credenziali e registrale sul nuovo hostname. Mantieni privato il backend non cifrato.

## Recupero

Un amministratore con il permesso Manage Users può ripristinare le passkey di un utente ordinario; solo il Super Admin può ripristinare quelle di un altro amministratore. Il ripristino del Super Admin non è disponibile dalla UI web. L'operatore deve autenticarsi nuovamente usando la password e il TOTP se configurato. Se non hai una passkey disponibile, usa il flusso esistente di password e TOTP/codice di recupero.

Per il recupero da parte dell'operatore locale, arresta l'istanza e usa la stessa immagine e gli stessi mount:

```bash
docker compose stop gokapi
docker compose run --rm gokapi --reset-passkeys admin
docker compose up -d gokapi
```

Il comando rimuove le passkey dell'account di destinazione e revoca sessioni e token API temporanei. Password e TOTP restano invariati. Esegui il backup congiunto del database e della directory di configurazione (incluso `totp.key` per gli account con TOTP registrato). Le chiavi private delle passkey restano sugli autenticatori. Credenziali pubbliche, contatori e identificatori utente condividono il record di autenticazione atomico specifico del fork in SQLite o Redis; la migrazione del database li conserva.

Le challenge scadono dopo cinque minuti, sono associate al browser e sono monouso. L'implementazione attuale presuppone un singolo processo server. Il riavvio elimina le challenge in attesa. Le immagini precedenti del fork non applicano lo stato di sessione relativo alle passkey e potrebbero sovrascrivere i nuovi campi delle credenziali: evita il downgrade dopo la registrazione senza una procedura verificata di backup/ripristino.

## Configurazione e risoluzione dei problemi

| Impostazione | Default | Requisiti |
| --- | --- | --- |
| GOKAPI_PASSKEY_ENABLED | true | Imposta false nell'ambiente del processo per disabilitare l'accesso con passkey; ricrea/riavvia il servizio dopo la modifica. |
| Authentication.Method | Selezionato al setup | Solo autenticazione interna |
| ServerUrl | URL pubblico selezionato al setup | HTTPS con hostname (anziché indirizzo IP), senza punto finale nell'hostname, credenziali, query o fragment |

Usa un certificato HTTPS fidato e l'URL pubblico esatto. L'assenza del pulsante delle passkey può indicare un browser non supportato, la funzionalità disabilitata, un URL non valido o un'autenticazione diversa da quella interna. L'RP ID è l'hostname; modificare soltanto PublicName non lo cambia. Dopo un'operazione riuscita di gestione delle passkey, il browser naviga alla pagina Account Security canonica. Aggiorna alla 2.7.2 o successiva e ricarica la pagina se gli script obsoleti in cache producono ancora Method Not Allowed dopo la conferma TOTP.

Per ulteriori indicazioni operative vedi [distribuzione](fork-deployment-it.md) e [TOTP](totp-it.md).

# Distribuzione, configurazione e operatività

[English](fork-deployment.md) | **Italiano**

## Docker Compose

Usa l'immagine del fork, anziché quella upstream di Docker Hub. Per distribuzioni riproducibili, fissa la release immutabile:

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

Apri http://localhost:53842/setup per una nuova installazione. Seleziona le modalità di storage e autenticazione e il livello di cifratura globale desiderato. Configura il Server URL esterno in modo che corrisponda all'indirizzo HTTPS pubblico. In questo esempio la porta del backend è associata all'interfaccia locale; se il reverse proxy è un altro container, collegalo tramite una rete Docker privata. Le immagini sono pubblicate per linux/amd64 e linux/arm64. La [documentazione upstream per il setup](https://gokapi.readthedocs.io/en/latest/setup.html) descrive le opzioni di base, S3, SSL e i provider di autenticazione.

## Riferimento delle configurazioni del fork

| Impostazione | Posizione | Default / valori | Effetto |
| --- | --- | --- | --- |
| GOKAPI_DEFAULT_DOWNLOADS | Ambiente | 1; intero non negativo | Download consentiti per default; 0 illimitati |
| GOKAPI_DEFAULT_EXPIRY_DAYS | Ambiente | 14; intero non negativo | Scadenza predefinita in giorni; 0 nessuna scadenza |
| GOKAPI_PASSKEY_ENABLED | Ambiente | true; booleano | Abilita/disabilita l'accesso con passkey in base a HTTPS e autenticazione interna |
| PublicName | config.json | Gokapi se vuoto | Nome dell'istanza e titoli delle pagine (campo upstream esistente) |
| ServerUrl | config.json | Valore dal setup | URL pubblico, inclusi origine HTTPS e prefisso opzionale |
| RedirectUrl | config.json | ./login nelle nuove installazioni del fork | Destinazione del redirect root/index; conserva i valori esistenti |
| Encryption.Level | config.json | Selezionato al setup: 0, 1, 2, 3 | Policy globale di storage/cifratura |
| EncryptionMode per utente | Database / UI Users / API | inherit, plain, e2ee | Policy per i nuovi upload; valori espliciti richiedono livello globale 0/3 |
| Credenziali TOTP e passkey | Database / UI Security | Non registrate inizialmente | Impostazioni di sicurezza per account |
| Tema | theme.json / UI Appearance | Preset Default | Impostazioni grafiche globali, vedi [temi](themes-it.md) |

Le due variabili dei default di upload e il flag delle passkey sono impostazioni d'ambiente non persistenti, lette all'avvio. I valori negativi dei default di upload vengono ricondotti ai valori predefiniti integrati. Impostali in Compose e ricrea il container per applicare le modifiche all'ambiente. Non servono modifiche manuali al database. Le variabili di configurazione di base, tra cui `GOKAPI_CONFIG_DIR`, `GOKAPI_CONFIG_FILE`, `GOKAPI_DATA_DIR`, `GOKAPI_TRUSTED_PROXIES`, `GOKAPI_CHUNK_SIZE_MB`, `GOKAPI_MAX_FILESIZE` e `GOKAPI_MAX_MEMORY_UPLOAD`, restano documentate nel [riferimento avanzato upstream](https://gokapi.readthedocs.io/en/latest/advanced.html).

```bash
docker compose up -d --force-recreate gokapi
```

## Stato persistente e backup

Percorsi Docker predefiniti (adattali alla directory di configurazione e al backend del database):

| Percorso o servizio | Contenuto |
| --- | --- |
| /app/config/config.json | Impostazioni principali, autenticazione e cifratura |
| /app/config/cloudconfig.yml | Credenziali/impostazioni S3 opzionali |
| /app/config/totp.key | Chiave privata di cifratura TOTP da 32 byte (quando creata); proteggere con permessi 0600 |
| /app/config/theme.json | Impostazioni opzionali dell'aspetto dell'istanza |
| /app/config/theme-backgrounds/ | Sfondi dei temi caricati |
| /app/data/ | Contenuti dei file nello storage locale, file temporanei, log e altri dati |
| Database SQLite o Redis | File, utenti, chiavi API, sessioni, metadati E2EE, policy utente, record MFA |
| Bucket S3 (se configurato) | Contenuti degli oggetti |

Esegui il backup di configurazione, database e storage dei file insieme, con uno snapshot coerente. Per SQLite, arresta il container prima di copiare i volumi o usa un metodo di backup SQLite coerente. Per Redis, usa la procedura di backup supportata. Conserva la chiave TOTP insieme al database ed esegui separatamente il backup della chiave di recupero E2EE di ciascun account. Includi eventuali mount per CSS/JS/favicon personalizzati. La directory di configurazione deve restare privata; solo gli sfondi caricati dei temi sono intenzionalmente pubblici.

## Aggiornamento di un'installazione esistente

1. Esegui il backup dei dati persistenti, del database e della configurazione e annota il digest o il tag immutabile dell'immagine corrente.
2. Mantieni la configurazione esistente di autenticazione, database, storage e cifratura globale. Il fork migra automaticamente gli schemi SQLite e Redis; gli utenti esistenti ereditano inizialmente la policy globale quando si migra da una versione priva di override.
3. Imposta il tag dell'immagine del fork desiderata in Compose ed esegui:

```bash
docker compose pull gokapi
docker compose up -d gokapi
docker compose logs --tail=100 gokapi
```

4. Verifica le modalità di login e recupero esistenti, i link, i download, gli upload, le chiavi E2EE e le impostazioni per account. Usa Appearance solo se desideri modificare l'aspetto predefinito.

**Rollback:** evita di avviare direttamente un binario upstream o precedente sullo stato già migrato. Le versioni prive di MFA nativa possono ignorare le credenziali registrate o consentire l'accesso con la sola password. Le versioni precedenti allo schema di cifratura per utente potrebbero non applicare la E2EE obbligatoria. Se serve un downgrade, ripristina lo snapshot precedente all'aggiornamento e l'immagine corrispondente. La riconfigurazione del livello di cifratura globale è un'operazione distinta: vedi [policy di cifratura](encryption-policy-it.md).

## HTTPS e reverse proxy

Usa l'autenticazione interna per [TOTP](totp-it.md) e [passkey](passkeys-it.md) native. Imposta l'URL pubblico configurato esattamente all'URL HTTPS usato dai browser. Ad esempio, `https://files.example.org/` o `https://example.org/share/` quando il proxy rimuove il prefisso `/share`. L'origine delle passkey include schema, host e porta non predefinita, mentre l'RP ID è l'hostname. L'origine fidata non deve derivare dagli header in ingresso. Segui le indicazioni upstream sui proxy fidati e mantieni il backend privato. OIDC e autenticazione tramite header fidati restano a carico del provider esterno. Con autenticazione disabilitata, il reverse proxy deve proteggere i percorsi amministrativi e quelli relativi alle API; la modifica di Appearance è disabilitata.

Gli esempi di proxy e la configurazione TLS dipendono dalla rete. Consulta i [requisiti upstream per setup e reverse proxy](https://gokapi.readthedocs.io/en/latest/setup.html). Le anteprime su object storage richiedono CORS per permettere al browser di recuperare i byte del file.

## Identità dell'istanza e redirect

Per distinguere due istanze già operative, modifica soltanto `PublicName` nella configurazione principale e riavvia, oppure modifica il tema da Appearance senza riavviare.

```json
{
  "PublicName": "Private Share",
  "RedirectUrl": "./login"
}
```

Questo è un frammento da integrare nella configurazione esistente, non un config.json completo. Il nome pubblico riguarda l'identità grafica; cambiarlo non rinomina gli account né modifica l'origine pubblica. Mantieni intatta la configurazione restante.

Il fork gestisce `/` e `/index` tramite lo stesso handler di redirect iniziale. `/index.html` reindirizza all'index. Le destinazioni vuote/non valide e quelle che produrrebbero un loop verso la pagina iniziale portano al login. Restano supportate le destinazioni HTTP(S) esterne. Il percorso relativo `./login` conserva i prefissi del reverse proxy. Il setup iniziale lo usa per default; gli aggiornamenti conservano le destinazioni configurate precedentemente, incluso un eventuale redirect storico al repository upstream.

```bash
curl -I https://files.example.org/
docker compose exec -T gokapi cat /app/config/config.json | jq '{PublicName, RedirectUrl, ServerUrl}'
docker compose restart gokapi
```

Per cambiare il nome di accesso del Super Admin, usa la procedura di riconfigurazione supportata, invece di modificare soltanto `Authentication.Username`: i nomi degli account sono conservati nel database. Verifica che il nome di destinazione non sia già in uso ed esegui un backup. La riconfigurazione revoca le sessioni e può avere ulteriori effetti se vengono modificate le impostazioni di cifratura.

## Risoluzione dei problemi

| Sintomo | Verifica |
| --- | --- |
| La root apre GitHub upstream | RedirectUrl esistente; imposta ./login e riavvia |
| La gestione delle passkey restituisce Method Not Allowed | Aggiorna almeno alla 2.7.2; svuota la cache frontend/proxy obsoleta e usa la pagina GET canonica /account/security |
| Pulsante passkey assente | Autenticazione interna, ServerUrl HTTPS esatto con hostname, GOKAPI_PASSKEY_ENABLED e browser compatibile |
| TOTP non disponibile | Autenticazione interna e ServerUrl HTTPS; controlla l'orario di sistema e la chiave persistente |
| Impossibile caricare in chiaro o usare una richiesta di file | Controlla la policy di cifratura dell'account e la risposta API della configurazione |
| Anteprima assente | MIME/estensione supportati, dimensione, tipo di cifratura e CORS S3 |
| Il tema torna al default | Mount persistente della configurazione, theme.json valido, disponibilità immagine e permessi di scrittura |
| Modifiche al tema non visibili | Ricarica la pagina, verifica che /theme.css non sia in cache sul proxy e controlla gli override CSS personalizzati |

Dalla 2.7.2, le versioni degli asset frontend generati incorporano sia la versione upstream sia FORK_VERSION. Per un comportamento coerente della cache è consigliata l'immagine immutabile della release. Il CSS dei temi usa no-store; gli URL delle immagini caricate usano hash del contenuto. Vedi [automazione delle release](custom-release-automation-it.md) per la semantica delle versioni.

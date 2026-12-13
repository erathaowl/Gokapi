# Policy di cifratura per utente

[English](encryption-policy.md) | **Italiano**

Dalla versione 2.7.0 del fork, una singola istanza può ospitare contemporaneamente account in chiaro e account con cifratura end-to-end obbligatoria.

## Cifratura globale e policy degli account

| Encryption.Level globale | Inherit | Plain esplicito | E2EE esplicito |
| --- | --- | --- | --- |
| 0, nessuna cifratura | Default del server (upload in chiaro dal browser) | Supportato | Supportato |
| 1, cifratura lato server | Default del server | Non supportato | Non supportato |
| 2, cifratura lato server | Default del server | Non supportato | Non supportato |
| 3, cifratura end-to-end | Upload E2EE dal browser; comportamento di upload originario per gli account con policy ereditata | Supportato | Supportato |

I livelli globali 1/2 mantengono il comportamento upstream di cifratura lato server. Consulta il [riferimento upstream del setup](https://gokapi.readthedocs.io/en/latest/setup.html) per distinguere queste modalità globali di cifratura.

| UI Users | Valore API | Enum memorizzato | Effetto sui nuovi upload |
| --- | --- | --- | --- |
| Inherit | inherit | 0 | Policy globale esistente e comportamento API originario |
| Level 0 - Plain | plain | 1 | Solo in chiaro |
| Level 3 - E2EE | e2ee | 2 | Richiede cifratura end-to-end lato browser; rifiuta il contenuto in chiaro |

I valori enum memorizzati sono la rappresentazione interna nel database, distinta dai numeri dei livelli globali di cifratura. Usa la UI o le API invece di modificare direttamente il database.

## Configurare due account

1. Imposta il livello globale 0 o 3 per l'istanza.
2. Accedi come Super Admin e apri **Users**.
3. Seleziona **Level 0 - Plain** per l'account in chiaro e **Level 3 - E2EE** per l'account cifrato.
4. Accedi all'account cifrato e completa l'inizializzazione E2EE se richiesta. Salva la sua chiave di recupero in sicurezza fuori dal browser.
5. Verifica la configurazione effettiva ed esegui upload e download di prova per entrambi gli account.

Il Super Admin può modificare qualsiasi account, incluso il proprio. Un amministratore con il permesso Manage Users può modificare soltanto gli account ordinari, senza poter modificare un altro amministratore o il Super Admin. Le modifiche vengono registrate nei log e si applicano immediatamente ai nuovi upload. Il contenuto dei file esistenti, i link e le chiavi di recupero storiche restano intatti.

## Applicazione delle policy agli upload e alle operazioni sui file

| Operazione | Plain esplicito | E2EE esplicito |
| --- | --- | --- |
| Upload dal browser | In chiaro | E2EE dopo l'inizializzazione |
| Upload ordinario in chiaro da API/CLI | Consentito con permessi adeguati della chiave | Rifiutato |
| Richieste pubbliche di file | Consentite con permessi adeguati | Creazione/upload bloccati; richieste esistenti conservate |
| Nuova assegnazione di file/cambio proprietario | Solo in chiaro | Deve rispettare la policy e le restrizioni esistenti sulle operazioni E2EE |

Una richiesta pubblica di file esistente può accettare nuovamente upload se il proprietario torna a una policy che consente i file in chiaro. Gli account con policy ereditata mantengono il comportamento API originario upstream: su un server con livello globale 3 il percorso delle richieste pubbliche può ancora caricare senza E2EE. Seleziona E2EE esplicito per renderla obbligatoria. Il server controlla la policy durante upload e completamento, isola gli ID dei chunk temporanei e lo stato di elaborazione per account/richiesta/modalità di cifratura e rifiuta il completamento se la policy o il proprietario della richiesta sono cambiati.

Per i file E2EE esistenti, le normali operazioni lato server non consentono anteprima, trasferimento a un altro proprietario, sostituzione, duplicazione o download come ZIP. Gli account Plain possono ancora accedere ai propri file E2EE storici dopo averli sbloccati. Mantieni l'URL di download completo, incluso il fragment, quando condividi file E2EE. Il server verifica la modalità dichiarata e i vincoli della sessione browser; non può dimostrare l'autenticità crittografica di byte arbitrari cifrati dal client senza la chiave di decifratura. Usa HTTPS e considera affidabile il JavaScript distribuito dall'istanza. Il progetto E2EE non è stato sottoposto a un audit indipendente.

## Riferimento API

Leggi la configurazione effettiva con una chiave API dotata del permesso Upload:

```bash
curl -H "apikey: $GOKAPI_API_KEY" \
  https://files.example.org/api/info/config
```

Esempio di risposta per un utente E2EE esplicito (i limiti dimensionali dipendono dalla configurazione del server):

```json
{
  "MaxFilesize": 102400,
  "MaxChunksize": 45,
  "EndToEndEncryptionEnabled": true,
  "EncryptionMode": "e2ee",
  "PlaintextUploadsAllowed": false
}
```

`EncryptionMode` è la policy configurata dell'account, `EndToEndEncryptionEnabled` indica la modalità effettiva del browser e `PlaintextUploadsAllowed` indica se è consentito un upload in chiaro. Per gli account con policy ereditata, il comportamento API originario può differire dal flag effettivo di cifratura del browser.

Modifica la policy con una chiave dotata del permesso Manage Users appartenente a un amministratore autorizzato:

```bash
curl -X POST https://files.example.org/api/user/encryption \
  -H "apikey: $GOKAPI_ADMIN_API_KEY" \
  -H 'userid: 7' \
  -H 'encryptionMode: e2ee'
```

Gli header obbligatori sono `userid` (ID numerico di destinazione) e `encryptionMode` (`inherit`, `plain`, `e2ee`). La risposta restituisce il JSON dell'utente aggiornato (il campo encryptionMode ereditato, con valore zero, può essere omesso nel JSON). Una policy/modalità globale non valida viene rifiutata; le richieste non autorizzate restituiscono un errore. La E2EE obbligatoria usa il token temporaneo e il contesto dell'account del browser autenticato per le operazioni E2EE protette e il completamento dei chunk, anziché una chiave permanente per upload in chiaro. Vedi la [specifica OpenAPI](../openapi.json).

## Chiavi, migrazione e backup

Ogni account dispone di metadati E2EE e chiave di recupero indipendenti. Il local storage del browser usa `gokapi:e2e:<user-id>`; il valore precedente `e2ekey` viene migrato solo dopo la validazione riuscita dei metadati di quell'account. Una chiave mancante o errata non causa mai la rigenerazione automatica di una chiave E2EE esistente. Usa il flusso di setup/sblocco E2EE per i file cifrati storici anche dopo il passaggio a Plain. Conserva le chiavi di recupero in sicurezza fuori dallo storage del browser; perderle può rendere inaccessibili i contenuti cifrati.

Gli schemi SQLite 17 e Redis 9 conservano le policy e preservano i dati precedenti durante l'aggiornamento. Gli account esistenti hanno Inherit come default. Esegui il backup di database, configurazione, storage dei file e chiavi di recupero E2EE prima di aggiornare o riconfigurare.

Il passaggio tra i livelli globali 0/3 preserva file esistenti e chiavi E2EE, mantenendo attive le policy esplicite degli account. Prima di selezionare la cifratura globale lato server di livello 1/2, riporta tutti gli account a Inherit. Cambiare la cifratura lato server può far scadere i file cifrati dal server. Un ripristino globale E2EE deliberato interessa gli account con policy ereditata, facendo scadere i loro file cifrati, mentre preserva le policy e le chiavi esplicite. La riconfigurazione può revocare le sessioni. Prima di un downgrade ripristina il backup corrispondente precedente all'aggiornamento.

Vedi [distribuzione e rollback](fork-deployment-it.md) e il [codice delle policy utente](../internal/encryption/UserPolicy.go).

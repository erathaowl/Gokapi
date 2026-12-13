# Valori predefiniti degli upload, upload dagli appunti e anteprime dei file

[English](uploads.md) | **Italiano**

## Valori predefiniti degli upload configurabili

Imposta le variabili d'ambiente opzionali sul server:

```yaml
environment:
  GOKAPI_DEFAULT_DOWNLOADS: "10"
  GOKAPI_DEFAULT_EXPIRY_DAYS: "30"
```

| Variabile | Default se non impostata | Valore speciale |
| --- | --- | --- |
| GOKAPI_DEFAULT_DOWNLOADS | 1 | 0 = download illimitati |
| GOKAPI_DEFAULT_EXPIRY_DAYS | 14 | 0 = nessuna scadenza |

Usa interi non negativi; i valori negativi vengono ricondotti ai default integrati. Ricrea o riavvia il processo dopo averne modificato l'ambiente. I valori non vengono scritti in config.json. La UI di upload usa i default del server salvo che il browser abbia salvato scelte precedenti; i valori espliciti hanno precedenza. Se la UI conserva una scelta precedente, cancella le preferenze di upload salvate per quel sito o imposta i valori manualmente. Le richieste pubbliche di upload mantengono le proprie regole di scadenza e numero di file.

Gli upload ordinari verso `POST /api/files/add` usano i corrispondenti campi multipart del form. Il completamento dei chunk tramite `POST /api/chunk/complete` usa gli header `allowedDownloads` e `expiryDays`. Omettere questi input seleziona i default configurati sul server; passare esplicitamente 0 seleziona un valore illimitato. Per il completamento dei chunk, anche expiryDays superiore a 100000 seleziona una scadenza illimitata, come nel comportamento API ereditato. Le altre operazioni API (es. modifica o duplicazione di condivisioni esistenti) mantengono la semantica originaria. Vedi [OpenAPI](../openapi.json).

```bash
# Explicit values override server defaults.
curl -X POST 'https://files.example.org/api/files/add' \
  -H "apikey: $GOKAPI_API_KEY" \
  -F 'file=@example.txt' \
  -F 'allowedDownloads=0' \
  -F 'expiryDays=7'
```

Ometti gli ultimi due campi del form per utilizzare i default del server. La chiave deve avere il permesso Upload e la policy di cifratura dell'account deve consentire gli upload API in chiaro. Vedi [cifratura per utente](encryption-policy-it.md).

## Upload dagli appunti (desktop e mobile)

1. Copia un file, un'immagine, un URL o del testo da un'altra applicazione.
2. Apri la pagina di upload autenticata o una richiesta pubblica di file.
3. Imposta prima le opzioni di upload nella pagina amministrativa, quindi premi **Paste from clipboard** (o Ctrl/Cmd+V su desktop, fuori dai campi di input).
4. Se il browser nega l'accesso agli appunti, tieni premuto il campo di incolla nativo visualizzato e seleziona Incolla. Usa il normale selettore di file se l'app sorgente non rende disponibili i byte del file.
5. Gli upload amministrativi vengono messi in coda immediatamente con le impostazioni correnti; per le richieste pubbliche di file occorre premere **Upload Files**.

La lettura programmatica degli appunti richiede un contesto sicuro (HTTPS o localhost) e il permesso del browser. L'evento di incolla nativo è l'alternativa quando la lettura programmatica non è disponibile. Testo e link diventano file UTF-8 denominati `pasted-text.txt` e `pasted-link.txt`. I nomi dei file binari esistenti vengono conservati se forniti; altrimenti viene generato un nome come `pasted-image.png` in base al MIME type. Le rappresentazioni alternative di uno stesso elemento negli appunti non vengono intenzionalmente caricate due volte. I normali campi di testo e password e le modali aperte conservano il comportamento standard dell'incolla.

iOS Safari e Android Chrome possono rendere disponibili solo testo o immagini per alcune applicazioni sorgente, in particolare i file manager. Il supporto del browser per contenuti binari arbitrari negli appunti non è garantito. La funzionalità utilizza la pipeline esistente di upload/cifratura, rispetta i limiti di caricamento e non aggira le restrizioni della E2EE obbligatoria.

## Anteprime dei download pubblici

La pagina di download mostra **Preview** per i formati supportati che rispettano i limiti dimensionali e non richiedono decifratura lato client. Aprila per recuperare il file tramite il normale endpoint protetto di download.

| Formato | Esempi | Dimensione massima |
| --- | --- | --- |
| Testo e sorgenti | txt, log, csv, tsv, json, xml, yaml, yml, toml, ini, conf, cfg, html, htm, svg, css, js, ts, py, go, sh, ps1, sql, c, cpp, h, java, rs, rb, php; text/* | 1 MiB |
| Markdown | md, markdown, mdown, mkd; text/markdown | 1 MiB |
| Immagini | jpg, jpeg, png, gif, webp, avif, bmp, ico, tif, tiff, heic, heif | 128 MiB |
| PDF | pdf | 128 MiB |
| Audio | mp3, m4a, aac, wav, ogg, oga, opus, flac, aif, aiff | 128 MiB |
| Video | mp4, m4v, webm, mov, ogv, mkv, avi | 128 MiB |

Le estensioni riconosciute e i MIME type supportati determinano l'anteprima. La visualizzazione di immagini, PDF e contenuti multimediali dipende dal supporto nativo del browser e dei codec; un'estensione riconosciuta non garantisce la riproduzione. I file oltre i limiti, quelli cifrati che richiedono decifratura lato client e i formati non supportati possono essere scaricati normalmente. I limiti sono fissi nell'implementazione attuale, anziché configurabili tramite variabili d'ambiente.

### Conteggio dei download e protezione

- Aprire un'anteprima recupera il file e consuma un download. **Save file** salva localmente i byte già ricevuti senza un'ulteriore richiesta. Una nuova anteprima o un nuovo download può consumare un altro download.
- I link protetti da password o scaduti restano soggetti ai controlli del server esistenti. L'anteprima non consente di aggirare la password di un file.
- La lettura dell'anteprima rispetta sia il limite fisso del formato sia la dimensione dichiarata del file.
- HTML e SVG vengono visualizzati come testo sorgente anziché eseguiti come documenti attivi. Markdown usa nodi e testo DOM sicuri, supporta titoli, paragrafi, enfasi, link, elenchi, citazioni, codice, tabelle e separatori orizzontali; non esegue HTML grezzo né carica immagini remote. La formattazione di documenti molto lunghi è limitata. Solo i link Markdown HTTP(S) diventano cliccabili.
- Il server non transcodifica i media né invia i contenuti delle anteprime a servizi esterni. Il browser mantiene in memoria i dati ricevuti.
- Per i redirect S3/presigned, CORS deve consentire all'origine pubblica di Gokapi di leggere la risposta. Un'anteprima fallita può comunque consumare un download se la richiesta ha raggiunto il server; se necessario, usa il normale flusso di download.

Consulta l'[implementazione delle anteprime](../internal/webserver/web/static/js/file_preview.js) e quella [degli appunti](../internal/webserver/web/static/js/all_public.js) per i formati supportati e il comportamento esatto.

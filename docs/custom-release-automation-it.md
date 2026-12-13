# Automazione delle release personalizzate

[English](custom-release-automation.md) | **Italiano**

Il fork compila il sorgente effettivamente presente nel checkout, includendo tutte le funzionalità del fork (default di upload, anteprime, appunti, TOTP, passkey, cifratura per utente e temi). Le patch storiche nella directory patches vengono conservate come riferimento, ma non sono più utilizzate per le build delle immagini di produzione.

## Trigger di build e tag

Il [workflow di build](../.github/workflows/custom-release.yml) si attiva dopo i push su qualsiasi branch, ogni notte alle 03:17 UTC e tramite avvio manuale. La build pianificata segue il master del fork, che può includere modifiche importate dal workflow separato di sincronizzazione upstream.

| Origine | Tag Docker pubblicati |
| --- | --- |
| master, default | latest, valore numerico di FORK_VERSION, dev, master |
| master, prima build di una nuova versione | Anche vX.Y.Z e una GitHub Release |
| altro branch | Nome del branch normalizzato (feature/totp diventa feature-totp) |
| avvio manuale con input tag | Solo il tag richiesto |

La versione numerica e latest sono tag mobili. Il tag vX.Y.Z identifica l'immagine immutabile della release e il suo esatto commit Git. I tag storici vX.Y.Z-fork restano invariati e vengono riutilizzati quando si ricompila una versione già rilasciata. Le nuove release hanno titolo Gokapi X.Y.Z. Aggiornare master senza incrementare FORK_VERSION aggiorna i tag mobili lasciando intatta la release immutabile. I tag dev e master esistenti restano alias di compatibilità del master testato. I branch diversi da master non possono sovrascrivere gli alias stabili o i tag di versione; i nomi in conflitto ricevono il prefisso branch-. I tag personalizzati manuali devono rispettare la sintassi dei tag Docker; i tag di release immutabili sono riservati.

Per pubblicare una nuova release, incrementa FORK_VERSION in una PR testata e integrala in master. Dopo il superamento di tutti i test, il workflow riserva un tag Git sul commit sorgente esatto, compila entrambe le architetture, pubblica l'immagine e crea la GitHub Release con il digest del manifest. Se la pubblicazione fallisce dopo aver riservato il tag, riesegui il workflow originale prima di passare a un'altra versione. I tag di release esistenti non vengono spostati. Se l'immagine immutabile manca, recuperala dal sorgente associato al tag invece di sovrascriverla con un altro commit.

Usa il selettore del branch del workflow per le build manuali. Un tag personalizzato sostituisce i default e non crea una release. Lascialo vuoto per pubblicare i tag normali.

## Validazione

Il workflow esegue i test JavaScript di anteprime, passkey e appunti, la generazione degli asset, le suite Go esistenti per storage locale, AWS mock, integrazione e configurazione di test AWS, il race detector per autenticazione, astrazione del database e persistenza dei temi e i test browser automatizzati Chromium/WebKit (passkey, cifratura per utente e aspetto). Quindi compila i binari AMD64 e ARM64 e pubblica un manifest Docker multipiattaforma. Qualsiasi test fallito blocca la pubblicazione.

Esegui gli stessi test localmente:

```bash
node --test tests/file_preview.test.cjs tests/passkey.test.cjs tests/clipboard_upload.test.cjs
go generate ./...
go test ./... -parallel 8 -count=1 -tags=test,awsmock
go test ./... -parallel 8 -count=1 -tags=test,noaws
go test ./... -count=1 -tags=test,noaws,integration
GOKAPI_AWS_BUCKET=gokapi GOKAPI_AWS_REGION=eu-central-1 GOKAPI_AWS_KEY=keyid GOKAPI_AWS_KEY_SECRET=secret go test ./... -count=1 -tags=test,awstest
go test -race -count=1 -tags=test,noaws ./internal/webserver/authentication/... ./internal/configuration/database/dbabstraction ./internal/configuration/theme
```

I test browser usano la versione Playwright fissata dai workflow:

```bash
npm install --prefix /tmp/gokapi-browser --no-save --ignore-scripts playwright@1.56.1
/tmp/gokapi-browser/node_modules/.bin/playwright install chromium webkit --with-deps
NODE_PATH=/tmp/gokapi-browser/node_modules go test -count=1 -tags=test,noaws,browser ./internal/webserver -run '^(TestPasskeyBrowser|TestPerUserEncryptionBrowser|TestThemeBrowser)$'
```

Per una build nativa locale, usa la versione Go indicata in go.mod ed esegui `go generate ./...` seguito da `go build -o gokapi ./cmd/gokapi`. Il Dockerfile personalizzato richiede binari Linux precompilati in `bin/gokapi-amd64` e `bin/gokapi-arm64` per le architetture di destinazione; segui i flag di build e la configurazione Buildx del workflow anziché costruire un'immagine upstream.

## Autenticazione e permessi

Il GITHUB_TOKEN integrato richiede contents: write e packages: write. Le credenziali Docker Hub non sono necessarie. Rendi pubblico il pacchetto GHCR per consentire i pull senza autenticazione.

## Sicurezza e immagini storiche

Il footer web usa la versione del fork incorporata da FORK_VERSION in fase di compilazione. I metadati di versione delle API e CLI upstream restano indipendenti. Evita di distribuire vecchie immagini del fork, immagini solo upstream o tag storici di branch su un database con account dotati di TOTP/passkey registrati o policy di cifratura esplicite per utente. I binari precedenti potrebbero ignorare i dati MFA del fork o non applicare la cifratura per utente. Il workflow di build non scarica più una release upstream per riapplicare un sottoinsieme di patch personalizzate. In questo modo le future immagini di produzione restano legate al fork completo e testato. Vedi [operatività e recupero TOTP](totp-it.md).

## Sincronizzazione notturna con master upstream

Il workflow separato [sync-upstream.yml](../.github/workflows/sync-upstream.yml) si attiva ogni giorno alle 02:43 UTC, prima della build del master del fork alle 03:17 UTC.

- Recupera `Forceu/Gokapi:master` e controlla se i relativi commit sono già inclusi nel `master` del fork.
- Quando sono presenti aggiornamenti, tenta un normale merge Git, preservando lo storico dei commit.
- `README.md`, `FORK_VERSION` e l'intera directory `.github/workflows/` restano esattamente come nel fork. Ciò esclude anche i nuovi workflow upstream, anziché importarli o abilitarli.
- I conflitti nei file protetti vengono risolti conservando la versione del fork. Qualsiasi altro conflitto interrompe la sincronizzazione senza eseguire il push.
- Gli avvisi sugli spazi ereditati da upstream vengono segnalati senza far fallire il merge; i fallimenti dei test Go e i conflitti reali restano bloccanti.
- Un merge riuscito esegue `go generate ./...` e `go test ./... -parallel 8 -count=1 -tags=test,noaws` prima di scrivere su `master`.
- Esegue il push solo se merge e test riescono. GitHub Actions usa il GITHUB_TOKEN integrato con `contents: write`.
- In caso di fallimento il workflow tenta di aprire una issue GitHub con il link ai log.

Il workflow di sincronizzazione supporta anche `workflow_dispatch` manuale con `dry_run=true` come default. Una simulazione verifica merge e test senza eseguire il push.

Nota: i push effettuati da GitHub Actions con il GITHUB_TOKEN integrato normalmente non attivano nuovi workflow `push`. La build pianificata separata del master del fork legge il master sincronizzato e pubblica i tag mobili di produzione dopo i test. Se la sincronizzazione termina dopo l'inizio della build, la build pianificata o manuale successiva includerà quei commit.

La protezione dei branch o i permessi dei workflow Actions possono impedire i push diretti. In tal caso aggiorna i permessi del repository o usa una policy di sincronizzazione basata su pull request.

## Documentazione Wiki

Le guide del fork in docs/ sono la fonte di riferimento per la documentazione collegata dal README e per la Wiki. Il workflow di pubblicazione copia le guide Markdown selezionate in pagine Fork-* in entrambe le lingue, converte i link interni per la navigazione Wiki e aggiorna una sezione di navigazione gestita in Home, con l'inglese come default e una sezione italiana distinta. Preserva le pagine Wiki estranee. Se la Wiki non è stata inizializzata su GitHub o il token del repository non può scriverci, la pubblicazione fallisce esplicitamente; vedi [manutenzione della documentazione](README-it.md).

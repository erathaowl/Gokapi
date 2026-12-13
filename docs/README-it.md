# Manutenzione della documentazione

[English](README.md) | **Italiano**

Inizia dalla [guida del fork](fork-it.md) per il riferimento completo delle estensioni e dalla [documentazione upstream in inglese](https://gokapi.readthedocs.io/en/stable/) per le funzionalità di base condivise. Le pagine Markdown del fork sono mantenute in questa directory; l'inglese resta la lingua predefinita e ciascuna traduzione italiana usa il suffisso -it.md.

- [Distribuzione, configurazione, migrazione e backup](fork-deployment-it.md)
- [Valori predefiniti degli upload, appunti e anteprime](uploads-it.md)
- [Policy di cifratura per utente e API](encryption-policy-it.md)
- [TOTP nativo, codici di recupero e ripristino amministrativo](totp-it.md)
- [Passkey WebAuthn native](passkeys-it.md)
- [Aspetto dell'istanza e immagini di sfondo](themes-it.md)
- [Automazione delle release, tag, sviluppo e test](custom-release-automation-it.md)

La GitHub Wiki è un repository Git separato. Il workflow [Publish fork wiki](../.github/workflows/publish-wiki.yml) verifica la conversione dei link, il numero di pagine, la presenza delle versioni linguistiche, la conservazione del contenuto non gestito e l'idempotenza sulle pull request di documentazione. Quindi pubblica le guide selezionate in inglese e in italiano quando cambia la documentazione su master oppure tramite avvio manuale, preservando le altre pagine esistenti. Gestisce esclusivamente le pagine Fork-* elencate nello script e un blocco di navigazione delimitato in Home.

Se il workflow non riesce a clonare la Wiki, inizializzala salvando una prima pagina Home nella scheda GitHub Wiki. Se la Wiki esiste ma GitHub non concede al token del workflow l'accesso, puoi configurare facoltativamente il secret Actions WIKI_TOKEN nel repository con una credenziale autorizzata alla scrittura della Wiki. Conserva il token esclusivamente come secret, mai nel codice. In alternativa usa la procedura locale seguente con il client Git già autenticato. Le credenziali non devono essere salvate nel repository.

```bash
git clone https://github.com/erathaowl/Gokapi.git
git clone https://github.com/erathaowl/Gokapi.wiki.git
python3 Gokapi/docs/publish_wiki.py Gokapi.wiki
cd Gokapi.wiki
git diff
git add Home.md Fork-*.md
git diff --cached --stat
git commit -m "Update fork documentation"
git push
```

Esamina eventuali istruzioni specifiche della Wiki prima di modificare o pubblicare. Il generatore aggiorna soltanto le pagine gestite e la sezione di link gestita in Home. Non elimina altri file e non esegue force-push. Modifica i documenti Markdown canonici nel repository principale, aggiornando entrambe le versioni linguistiche e conservando invariati i nomi delle impostazioni, gli esempi di codice e i valori tecnici, affinché README e Wiki restino allineati.

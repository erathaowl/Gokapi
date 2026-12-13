# Aspetto dell'istanza

[English](themes.md) | **Italiano**

La pagina **Appearance** è disponibile soltanto al Super Admin quando l'autenticazione dell'applicazione è abilitata. Scegli Default, Midnight Blue, Forest, Burgundy o Graphite; ciascuno include uno sfondo locale coordinato. Default conserva lo sfondo e lo stile originali di Gokapi. Personalizza i colori della pagina, delle superfici e degli accenti, scegli un altro sfondo o nessuna immagine e imposta dimensionamento, posizione e oscuramento dell'immagine. L'editor mostra un'anteprima locale delle modifiche prima di Save. Cancel scarta le modifiche non salvate; Reset defaults ripristina l'aspetto originale di Gokapi. Le modifiche si applicano dal caricamento successivo delle pagine, senza riavvio o disconnessione degli utenti.

## Persistenza e configurazione manuale

L'applicazione salva le impostazioni in `theme.json` accanto al file di configurazione principale, con gli sfondi personalizzati in `theme-backgrounds/`. Mantieni persistente il volume di configurazione Docker esistente. Se il file manca viene utilizzato l'aspetto originale; se è invalido viene registrato un avviso nei log e viene utilizzato il default. Su volumi in sola lettura il tema selezionato può essere visualizzato, ma il salvataggio dall'editor non è possibile.

Esempio di `theme.json`:

```json
{
  "Preset": "midnight",
  "BackgroundColor": "#101c30",
  "SurfaceColor": "#1d304b",
  "AccentColor": "#60a5fa",
  "BackgroundImage": "midnight",
  "BackgroundSize": "cover",
  "BackgroundPosition": "center",
  "BackgroundOverlay": 20
}
```

Le modifiche manuali vengono lette all'avvio. Durante l'editing manuale fornisci l'oggetto completo delle impostazioni; campi mancanti o non validi possono causare il ritorno a Default. Gli ID dei preset sono `default`, `midnight`, `forest`, `burgundy`, `graphite`. Lo sfondo può essere un qualsiasi ID di preset oppure `none`. Per uno sfondo personalizzato usa l'editor invece di modificare l'hash del contenuto generato. I colori usano la notazione RGB esadecimale a sei cifre. Sfondo e superfici devono avere un contrasto di almeno 4,5:1 rispetto al testo bianco; il colore del testo dei pulsanti con accento viene scelto automaticamente. Il dimensionamento è `cover` o `contain`, la posizione è `center`, `top` o `bottom` e l'overlay è una percentuale intera tra 0 e 100.

## Riferimento dei preset

| ID preset | Sfondo | Superficie | Accento | Immagine | Overlay |
| --- | --- | --- | --- | --- | --- |
| default | #212529 | #212529 | #0d6efd | default (JPG originale) | 0% |
| midnight | #101c30 | #1d304b | #60a5fa | midnight | 20% |
| forest | #14251d | #203b2d | #4ade80 | forest | 20% |
| burgundy | #29171f | #402630 | #e879a0 | burgundy | 20% |
| graphite | #141414 | #262626 | #b0b0b0 | graphite | 20% |

Tutti i preset usano cover e center come default. Selezionare un preset nell'editor carica i suoi valori coordinati; ciascuno può essere personalizzato.

| Campo JSON | Valori accettati |
| --- | --- |
| Preset | default, midnight, forest, burgundy, graphite |
| BackgroundColor | #RRGGBB, contrasto minimo 4,5:1 rispetto al testo bianco |
| SurfaceColor | #RRGGBB, contrasto minimo 4,5:1 rispetto al testo bianco |
| AccentColor | #RRGGBB, testo dei pulsanti nero/bianco scelto in base al contrasto |
| BackgroundImage | ID di un preset integrato, none o il valore custom- generato seguito da 64 caratteri esadecimali minuscoli |
| BackgroundSize | cover, contain |
| BackgroundPosition | center, top, bottom |
| BackgroundOverlay | Intero 0–100; ignorato per gli sfondi a tinta unita |

La configurazione del tema appartiene all'istanza, non al singolo utente. L'editor è disponibile solo quando l'autenticazione dell'applicazione è abilitata e l'utente è il Super Admin. Le route pubbliche `/theme.css` e `/theme/background/{id}` sono intenzionalmente accessibili prima del login; `GET/POST /appearance` è protetto. L'anteprima del browser è locale e Save rende persistenti le impostazioni; Cancel le scarta. I metadati theme-color possono colorare l'interfaccia dei browser mobile compatibili. Evita sfondi contenenti informazioni private.

## Immagini e sicurezza

Carica JPEG o PNG (massimo 5 MiB e 12 megapixel). Il server decodifica e ricodifica ciascuna immagine come JPEG, appiattendo la trasparenza su nero e rimuovendo i metadati. Le immagini personalizzate vengono memorizzate in base all'hash SHA-256 del contenuto e rimosse quando sono sostituite o il tema viene ripristinato. Le immagini e il CSS del tema sono pubblici affinché login, TOTP e pagine di download condivise abbiano lo stesso aspetto. Evita immagini sensibili. Gli URL esterni e il CSS arbitrario inserito nell'editor sono volutamente esclusi. Se l'autenticazione è disabilitata, configura il tema localmente.

Le impostazioni del tema e i file immagine sono indipendenti da database, credenziali utente, impostazioni di cifratura e sessioni. Salvataggio e ripristino usano protezione CSRF e scritture atomiche. Il file esistente `custom/custom.css` viene caricato dopo il foglio di stile del tema, anche nelle pagine di sicurezza dell'account. Il CSS del tema evita la cache; gli URL degli sfondi personalizzati cambiano quando cambia il contenuto. Le distribuzioni dietro reverse proxy con prefisso nel percorso usano URL relativi. La personalizzazione della favicon predefinita resta invariata. Il supporto per il colore dell'interfaccia mobile dipende dal browser.

## Test

La CI esistente esegue test di persistenza, validazione, autorizzazione e HTTP dei temi, race test dei temi e test browser responsive con Chromium e WebKit. I test browser includono anteprima, salvataggio, annullamento, sfondi personalizzati, ripristino e route con prefisso.

Gli override dei template personalizzati in una directory locale `templates/` devono essere aggiornati per includere il nuovo header del tema e la pagina Appearance, oppure rimossi per usare i template incorporati.

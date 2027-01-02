# paperless is a bit much?

**Shoebox** is a small, self-hosted archive for your letters, bills and contracts. Scan a page with your phone, Shoebox reads the text, guesses the date, sender and amount, and files the PDF into a plain folder by year and month. Then you find it again by searching for any word in it.

No Redis, no Celery, no PostgreSQL: one Go binary with a SQLite index, Tesseract for the text, and a mobile-first web app you can install on your phone's home screen.

<p><img src="docs/phone.png" alt="Shoebox on a phone: home, straightening a photographed letter, search results, a document"></p>

<p><img src="docs/home.png" alt="The start page on the desktop: search, scan and upload, deadlines, documents to review, recently filed"></p>

<p><img src="docs/review.png" alt="Review on the desktop: the recognized date, amount and sender, ready to file"></p>

<details>
<summary>More screens</summary>

<p><img src="docs/duplicate.png" alt="A second scan of the same letter next to the first one"></p>
<p><img src="docs/archive-dark.png" alt="The archive in dark mode, with folders, tags and senders"></p>
<p><img src="docs/storage.png" alt="Storage settings: the archive folder, the folder watcher and how to mount a NAS share"></p>
</details>

<details>
<summary>Through the year: the seasonal editions</summary>

<p><img src="docs/season-winter.png" alt="Winter: snow on the cards and a snowball"></p>
<p><img src="docs/season-newyear.png" alt="New Year: fireworks over the snow"></p>
<p><img src="docs/season-easter.png" alt="Easter: a bunny, eggs and a chick on the cards"></p>
<p><img src="docs/season-summer.png" alt="Start of summer: a meadow with butterflies on the cards"></p>
<p><img src="docs/season-halloween.png" alt="Halloween: cobwebs, a spider and bats"></p>
</details>

The letters in the pictures are made up; `e2e/screenshots.mjs` makes them all again.

## What it does

- **Scan with the phone, in the browser.** Live camera with page detection, drag the corners if needed, several pages per document, automatic straightening and a clean “document” look. Without HTTPS, it falls back to the phone's camera app and still straightens the photo.
- **Upload** PDFs and photos, from the phone or the desktop.
- **Text recognition** with Tesseract: every document becomes a searchable PDF. Optionally a **local AI model** (Baidu's OCR model or any vision model behind an OpenAI-compatible API such as vLLM, Ollama or llama.cpp) reads the pages too, and can suggest title, date, sender and amount.
- **Sorting on its own.** Sorting rules (any word, all words, exact text, regular expression, fuzzy for OCR typos) set the sender, tags and title. Every new scan and upload waits in **Review** with the facts already filled in, until someone files it.
- **It learns from your archive.** A new letter gets the tags and the sender that its most similar filed documents share. Shoebox also **suggests sorting rules**: a line that appears in every letter of one sender and in no other becomes a rule with one click.
- **Duplicates.** The same file twice is turned away. The same letter scanned again, or scanned and also downloaded, is recognized by its words, numbers, date and amount: Review shows both next to each other, and you decide which one goes. Monthly bills that only look alike are left alone. The archive you already have is looked through in the background (*Archive → Possible duplicates*).
- **Mark it on the page.** On the desktop, the pen next to a field opens the page: drag a box around the date, the amount or the sender, and Shoebox fills the field.
- **Pages afterwards.** Reorder, turn, remove or re-crop the pages of a document; the first version is kept.
- **A plain folder you own.** `archive/family/2026/10/2026-10-24_Stadtwerke_Stromrechnung.pdf`. Title, sender, tags and date are also written into the PDF itself, so the folder makes sense without Shoebox.
- **The folder works both ways.** Copy a PDF into the archive (for example straight onto the NAS into `family/2026/01`) and Shoebox adds it to the library, adds a text layer if it has none, and dates it by its folder. Files you move or delete there are followed.
- **Search** across the text, title, sender, tags, keywords and summary, with word beginnings (`strom` finds “Stromrechnung”), and by meaning with an embedding model (“Fahrzeug” finds the “Kfz-Versicherung”). Browse by year and month, tag or sender.
- **Move over from Paperless-ngx** in a few clicks: documents, tags, correspondents, document types, dates, notes, custom fields and matching rules, through its API. Paperless is only read; you can test with 50 documents and run it again.
- **Stamps.** “Eingang” / “Received” and “Bezahlt” / “Paid” with the date, burned into the PDF where the page has room; the unstamped version is kept.
- **Write letters.** DIN 5008 letters (form A or B, German or English) with your letterhead, logo and footer, a live preview, print, and on *Finish* a copy goes into the archive.
- **Home and Family.** Every account has a private Home (`archive/home/<username>`) that nobody else sees, admins neither: new scans and uploads land there, and from Review a document moves into Family (`archive/family`) with *Move to …*. The sorting rules, senders and tags of Family also sort what lands in a Home.
- **Libraries you share.** Separate archives, each in its own folder (another NAS share, or a folder next to the first), with their own tags, senders and rules: a private one, one for the household, one for the company. Each is shared with chosen accounts, who can edit or only read.
- **Accounts**, **passkeys** for signing in with the phone's or computer's screen lock, and **API tokens** for scripts and network scanners.
- **Ask your documents.** “Wann läuft der Handyvertrag aus?” With an AI model set up, *Ask* looks up the closest documents (by meaning with an embedding model, else by the question's words), only in the libraries you can see, and the model answers from those alone, naming them as [1], [2] with links; when they don't say, it says so. Sums and counts (“Was haben wir 2025 für Strom bezahlt?”) Shoebox works out itself over every matching document, with the list of items; the model only turns the question into a filter and puts the result into words. A search on the start page that ends in “?” goes there.
- **Share** a document from the phone or the browser: the system's share sheet gets the PDF (a mail with it attached, a messenger, AirDrop), also several chosen in the archive. Where a browser can't share files, the PDF is downloaded to attach by hand.
- **Deadlines and to-dos.** A deadline and what to do by then (set by hand, or found by the AI model) show on the start page under *To do*, the overdue ones first, until they are marked done.
- **A .md next to every PDF**, if you like: title, sender, tags, keywords, summary and deadline in a Markdown file with the same name, readable without Shoebox (any file manager, Obsidian); it moves along with the PDF.
- **Statistics for your own server.** `/api/metrics` in Prometheus/OpenMetrics text, JSON or InfluxDB line protocol (Prometheus, Grafana, VictoriaMetrics, Home Assistant, Uptime Kuma, Telegraf …), or Shoebox sends them every few minutes to a webhook, an InfluxDB or a Pushgateway. The private Homes only show up as their sum.
- **Dressed for the season.** For a few days a year something happens on the page, with a greeting and a small shoebox in the corner that wears the right hat and hops when documents have been read:
  - *New Year* (31 December and 1 January): fireworks, also wherever you click on an empty spot.
  - *Easter* (Palm Sunday to Easter Monday): a bunny that leaves eggs on the cards; touched, they hatch.
  - *Start of summer* (20 June to 4 July): a meadow that slowly grows on the cards, with butterflies, or fireflies in the dark theme.
  - *Halloween* (15 October to 1 November): cobwebs to sweep away, a shy spider, a few bats.
  - *Winter* (1 December to 6 January): snow that settles on the cards and rolls into snowballs in front of the pointer.

  *Settings → General* switches each one, its effects and the companion, per browser: automatic, always on or off. With reduced motion set, nothing moves.
- **Database backups** into the archive folder (the NAS) on a button press or every day.
- Tag colors, statistics for the curious, light and dark, phone and desktop (1080p and up).

## Install

### Proxmox: a new LXC container

On the Proxmox host, as root:

```bash
bash -c "$(curl -fsSL https://raw.githubusercontent.com/lcsfls/shoebox/main/deploy/proxmox/shoebox-lxc.sh)"
```

It asks for the container ID, CPU, memory, disk and network, and **where your PDFs should live**:

1. **A folder on the Proxmox host**, typically a NAS share: add it under *Datacenter → Storage → Add → NFS* first, it is mounted at `/mnt/pve/<name>`, then pick it (or a subfolder). It is passed into the container as a mount point.
2. **A new volume** on one of your Proxmox storages, with the size you choose.
3. **Inside the container disk.**

The container is unprivileged; Shoebox runs as an ordinary user and writes as user `101000` on the host. On a NAS share, let that user write (for example by mapping all users of the Proxmox host to one account for the share). At the end the script prints the address and the setup code for the first account.

### Debian or Ubuntu (VM, LXC you made yourself, small server)

```bash
curl -fsSL https://raw.githubusercontent.com/lcsfls/shoebox/main/deploy/install.sh | sudo bash
```

Updates: *Settings → Updates* shows new releases and installs them with one click (a backup first, then a restart; if the new version doesn't start, Shoebox goes back to the previous one), or every night by itself. Running the script again works too. Settings live in `/etc/shoebox.env`, logs in `journalctl -u shoebox`. Optional: `SHOEBOX_ARCHIVE=/mnt/nas/documents SHOEBOX_LANGS="deu eng fra"` in front of `bash`.

### Docker

```bash
git clone https://github.com/lcsfls/shoebox && cd shoebox
docker compose up -d --build
docker compose logs shoebox | grep "setup code"
```

`docker-compose.yml` shows how to put the archive on an NFS share.

## Good to know

- **The live camera, the app install and passkeys need HTTPS**, see [HTTPS or plain HTTP](#https-or-plain-http) below. On plain HTTP (say `http://192.168.1.50:8080` in the home network) scanning still works through the phone's camera app.
- **Install it as an app:** open Shoebox on the phone, then *Add to home screen*. It opens without browser bars and starts on the scanner with a long press on the icon (Android).
- **The database stays on the local disk** (`SB_DATA`). Only the PDFs go to the archive folder, which may be a network share. SQLite on NFS is not safe.
- **Backups:** the archive folder is the important part; the PDFs carry their own title, sender, tags and date. *Settings → Storage → Back up now* (or every day) also puts a copy of the database into `archive/.shoebox-backup/`, with notes, rules, accounts and the documents waiting in Review. The same page shows how to restore it.
- **Nothing is deleted right away.** Deleting a document moves the PDF into `SB_DATA/trash`. When Shoebox adds a text layer to a PDF you put into the archive, the untouched original is kept in `SB_DATA/originals`.

### HTTPS or plain HTTP

Browsers allow some things only on secure pages: HTTPS, or `localhost` on the computer itself. A plain `http://` address, also a local one in the home network, is not secure to them, whatever Shoebox does.

| | HTTPS with a host name | plain HTTP (e.g. `http://192.168.1.50:8080`) |
|---|---|---|
| Archive, search, Review, uploads, letters, settings | ✓ | ✓ |
| Scanning | live camera: page detection, takes the photo by itself, light | the phone's camera app (*Take a photo*) or the gallery; Shoebox still finds the page, lets you drag the corners and straightens it |
| Install as an app (home screen, opens offline) | ✓ | only a bookmark, no offline start |
| Passkeys | ✓ (a host name, not an IP address) | – |
| Password sign-in and API tokens | ✓ | work, but go over the network unencrypted |

To get HTTPS at home:

1. **A reverse proxy with a real domain** (recommended): Caddy, nginx or Nginx Proxy Manager with a Let's Encrypt certificate through the DNS challenge, which works for an address only reachable at home. A local DNS entry (router, Pi-hole, AdGuard) points the name to Shoebox's internal IP.
2. **Shoebox speaks HTTPS itself:** `SB_TLS_CERT` and `SB_TLS_KEY` point to a certificate and its key. A self-signed one makes every phone warn, so a real certificate is the better choice here too.
3. **Only to try it on one phone:** in Chrome on Android, `chrome://flags/#unsafely-treat-insecure-origin-as-secure`, enter Shoebox's address (e.g. `http://192.168.1.50:8080`) and restart Chrome. The live camera then works on that phone only; not for everyday use.

### OCRia-nano instead of Tesseract

[OCRia-nano](https://huggingface.co/llamaindex/OCRia-nano) by LlamaIndex is a small text recognition model (32 M parameters) that runs on the CPU, through LiteParse's `lit` tool. It reads German letters with umlauts, ß and € as well as Tesseract and is usually better on photos and tables; Shoebox puts its lines into the PDF as a hidden text layer, so the PDF stays searchable and selectable everywhere. About 1.5 s per page and up to about 450 MB of memory while it reads.

1. Install LiteParse (Node.js 18 or newer, **x86_64 only**): `SHOEBOX_OCRIA=1 bash install.sh`, or `docker build --build-arg OCRIA=1 …`, or by hand `npm install -g @llamaindex/liteparse`.
2. *Settings → Text recognition → Download OCRia-nano*: after asking, it loads the model from huggingface.co and ONNX Runtime from GitHub (about 110 MB) into the data folder. The model weights come under their own licence (a modified OpenRAIL), shown after the download.
3. Choose *OCRia-nano*. Whenever it fails or isn't there, Tesseract reads instead.

### A local AI model for reading

Under *Settings → Text recognition & AI*, enter the address of any OpenAI-compatible server (vLLM, Ollama, LM Studio, llama.cpp) and the model name. *Test connection* lists the models the server offers.

By default Tesseract keeps making the searchable PDF and the model's text is used for search and for recognizing the facts. With *Read with the model only, skip Tesseract*, the model reads alone: quicker on a small Shoebox server, but the PDF has no hidden text layer, so text can't be selected or searched in other PDF viewers (Shoebox's own search still finds everything). When the model fails or gives nothing, Tesseract steps in. With *Also let it sort*, an instruction-following model fills in title, date, sender and amount, picks tags from the library's own tags, adds keywords and a one-sentence summary, and finds deadlines with what to do by then (“Betrag überweisen”, “Widerspruch prüfen”). There is no learning period: with every letter the model gets the library's tags and the most similar letters already filed as examples, and its answer is held to a JSON schema and checked field by field (tags only from the library's words, real dates, no deadline before the letter). Sorting rules still win, and everything still waits in Review. Deadlines show on the start page under *To do* until they are marked done. *Documents from before* lets the model go through an existing archive (or one imported from Paperless) in the background; *Ask the AI* on a document does one.

**Which model?** Two good choices as of late 2026; the leaderboards move fast, so try one on a few of your own letters:

| | for | serve it |
|---|---|---|
| **PaddleOCR-VL 1.6** (Baidu, 0.9 B) | the best plain reading for its size, little GPU memory; it only reads, so leave *Also ask for title …* off | `vllm serve PaddlePaddle/PaddleOCR-VL-1.6 --trust-remote-code --port 8000` (vLLM 0.11.1 or newer); set the prompt to `OCR:` |
| **Qwen3-VL 8B Instruct** | reads well and also fills in title, date, sender and amount | Ollama: `ollama pull qwen3-vl:8b-instruct` (about 6 GB at 4 bit), address `http://gpu-box:11434/v1`; or `vllm serve Qwen/Qwen3-VL-8B-Instruct --port 8000` |

**Search by meaning:** enter an embedding model (and its server, if it isn't the one above). Shoebox then indexes every document in the background, in pieces, and the search also finds what is meant: “Fahrzeug” finds the “Kfz-Versicherung”. Hits by words and by meaning are mixed; those found only by meaning say so. A good choice is **bge-m3** (multilingual, `ollama pull bge-m3`, about 1.2 GB, runs on the CPU too); changing the model indexes everything again.

**With 12 GB of graphics memory**, Ollama holds Qwen3-VL 8B Instruct (about 6 GB at 4 bit) and bge-m3 (about 1.2 GB) side by side: one server for reading, sorting and search by meaning.

On a smaller graphics card the 2 B model (`qwen3-vl:2b`, its instruct tag) can be enough for printed letters. Take the *instruct* variants: the others think out loud before they answer, which is slow and ends up in the text. For a vLLM server the address is `http://gpu-box:8000/v1`.

### Moving from Paperless-ngx

*Settings → Import from Paperless*: the Paperless address and an API token (in Paperless: your profile → *API Auth Token*). *Connect and count* shows what will come over; *Test with the newest 50* imports a sample. Correspondents become senders, document types become tags like `type:Rechnung`, matching rules become sorting rules. Paperless' learned “Auto” matching can't be copied; Shoebox says how many items use it. Run the import as often as you like: documents already there are skipped.

### Settings

| Variable | Default | |
|---|---|---|
| `SB_LISTEN` | `:8080` | address and port |
| `SB_DATA` | `./data` | database, review inbox, caches, trash (local disk) |
| `SB_ARCHIVE` | `$SB_DATA/archive` | the archive folder (may be a NAS share) |
| `SB_TRUST_PROXY` | `false` | take the client address from `X-Forwarded-For` (behind a reverse proxy) |
| `SB_TLS_CERT`, `SB_TLS_KEY` | | serve HTTPS directly |

Everything else (file name pattern, review behaviour, languages, the AI model, how often the archive folder is checked) is set in the app.

## Development

```bash
cd web && npm install && npm run build && cd ..   # the app (Svelte 5, built with esbuild)
go run .                                          # needs tesseract, poppler-utils, qpdf, exiftool
go test ./...                                     # unit and integration tests (with Tesseract installed)
cd web && npm test                                # scanner math and helpers
```

CI also runs the whole thing in a browser (`e2e/`), including the camera scanner, the folder watcher and a Paperless import against a stand-in API, and keeps screenshots of every screen.

> **Built with AI.** Shoebox was written by Claude (Anthropic's AI model) in conversation with its maintainer, and tested end to end. Read the code before you trust it with important papers, keep backups, and keep it in your home network or behind a reverse proxy.

## License

[AGPL-3.0](LICENSE)

[English](README.md) · [Русский](README.ru.md) · **Oʻzbekcha**

# bdv

**bdv — [beads](https://github.com/steveyegge/beads) (`bd`) vazifa trekeri uchun tez va minimalistik terminal interfeysi (TUI): siz va dasturlash uchun sunʼiy intellekt agentlaringiz (Claude Code, Codex, Cursor va boshqalar) beads’da yuritadigan vazifalar daraxtini qoʻshni terminalda real vaqtda kuzating.**

[![CI](https://github.com/nizom333/bdv/actions/workflows/ci.yml/badge.svg)](https://github.com/nizom333/bdv/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/nizom333/bdv)](https://github.com/nizom333/bdv/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/nizom333/bdv)](go.mod)
[![License: MIT](https://img.shields.io/github/license/nizom333/bdv)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/nizom333/bdv)](https://goreportcard.com/report/github.com/nizom333/bdv)

```text
demo-app    Tasks   Specs 2

╭─ ◆ Tasks (10) ─ ◐ 2 ○ 8 ⊘ 2 ──────────╮╭─ demo-app-k3f ──────────────────────────────────────────────╮
│ ▾ P0 · critical · 1                   ││ Checkout flow                                               │
│     ○ x2b Prices rounded wrong for JPY││ ─────────────────────────────────────────────────────────── │
│ ▾ P1 · high · 7                       ││ Status     IN PROGRESS    Priority  P1 · high               │
│   ▾ ◐ k3f Checkout flow               ││ Type      epic                                              │
│   ├── ◐ k3f.2 Payment provider integr…││ Labels    shop · payments                                   │
│   ├── ○ P2 k3f.3 ⊘ Order confirmation…││ Created   2026-11-18      Updated   2026-11-20              │
│   └── ○ P2 k3f.4 ⊘ Retry failed payme…││                                                             │
│   ▾ ○ p7a Product search              ││ Description ─────────────────────────────────────────────── │
│   ├── ○ p7a.1 Search index for produc…││ Customers can pay for the cart in one step.                 │
│   └── ○ P2 p7a.2 Typo-tolerant queries││                                                             │
│ ▾ P3 · low · 1                        ││ • Card payments through the payment provider                │
│     ○ m4e Upgrade Go toolchain        ││ • Order confirmation email                                  │
│ ▾ P4 · backlog · 1                    ││ • Retry on network errors                                   │
│     ○ q8r Dark mode for admin panel   ││                                                             │
│                                       ││ ## Out of scope                                             │
│                                       ││                                                             │
│                                       ││ Gift cards and split payments.                              │
│                                       ││                                                             │
│                                       ││ Children ────────────────────────────────────────────────── │
╰───────────────────────────────────────╯╰─────────────────────────────────────────────────────────────╯
updated 02:11:12                                                [ ] tabs · / search · m comment · ? help
```

Yuqori qatorda loyiha nomi va varaqlar (tabs) (navbat ishlayotgan boʻlsa, uning holati ham); statuslar boʻyicha vazifalar soni — vazifalar roʻyxati sarlavhasida (`◐ 2 in progress · ○ 85 open · ⊘ 29`; soʻz bilan sigʻmagani belgi bilan koʻrsatiladi, belgilarni `?` tushuntiradi). Pastda chapda ota–bola bogʻlanishlari asosidagi vazifalar daraxti, oʻngda tanlangan vazifaning toʻliq kartochkasi, eng pastda holat qatori. Maʼlumotlar har 10 soniyada oʻzi yangilanadi, shuning uchun agent vazifalarni yaratib, oʻzgartirib va yopib turganda bdv’ni ochiq qoldirish mumkin. bdv interfeysi ingliz va rus tillarida; oʻzbek tilidagi interfeys hozircha yoʻq.

bdv maʼlumotlaringizga ehtiyotkorlik bilan munosabatda boʻladi. Yozish amallari faqat bir nechta: izoh qoʻshish (`m`), u `bd comments add <id> -f <vaqtinchalik fayl>` sifatida yuboriladi; bazasi yoʻq loyihada `bd init`; agar ketma-ket ID tanlangan boʻlsa, oʻsha `bd init` dan keyin darhol `bd config set issue_id_mode counter`; sozlamalar ekranidan (`s`) `bd config set` / `bd config unset` — har biri `y` bilan tasdiqlangandan keyin; oʻz guruhlaringiz yorliqlari, `bd label add|remove <id>… group:<nom>` — guruh nomini kiritib `Enter` bosganingizdan keyin (`t`/`T`) yoki `bdv group` dan. `bd` ning qolgan barcha chaqiruvlari `--readonly` bilan ishlaydi, jumladan bdv toʻxtagan baza serverini koʻtaradigan `bd --readonly dolt start` ham (pastga qarang). Agent oynasi (`a`) va navbat bd ga oʻzlari yozmaydi: ular Claude Code sessiyalaringizga yozadi, `claude --bg` ni ishga tushiradi va faqat `~/.config/bdv/config.json` ga (oʻz tugmalaringiz ham shu yerda; boʻlim yozilayotganda yonida `config.json.lock` turadi, ikki bdv bir-birini oʻchirib yubormasligi uchun) hamda vazifalar qayerga yuborilgani va navbat holati haqidagi oʻz yozuvlariga, `~/.local/state/bdv/projects/` dagi har loyiha uchun alohida faylga yozadi. Loyiha koʻrinishi ham shu yerda (`<papka>-<xesh>.view.json`, «Filtrlar va koʻrinish» ga qarang). bdv ochgan vazifa sessiyasidan qisqa qoida qadamlar rejasini vazifa metadata sida yuritishni soʻraydi (`bd update <id> --set-metadata progress_…`, agent oynasi haqidagi boʻlimda **Progress** ga qarang): bu yozuvni agent oʻz sessiyasida qiladi, agent sozlamalaridagi `progress` / `прогресс` bandi esa qoidani oʻchiradi. `bdv skill install` faqat siz ishga tushirganingizda Claude Code papkalariga `skills/bdv/SKILL.md` ni yozadi.

## Imkoniyatlar

- **Vazifalar daraxti** ota–bola bogʻlanishlari boʻyicha: ochiqlari yuqorida, yopilganlar va hodisalar soʻramaguningizcha yashirin (`c`, `e`), ID loyihaning umumiy prefiksisiz koʻrsatiladi.
- **Ustuvorlik guruhlari**: ildiz vazifalar `P0`…`P4` sarlavhalari ostida (`p` yoqadi va oʻchiradi); guruh kartochkasi uning vazifalarini sanab beradi.
- **Varaqlar**: Tasks, Specs (`███░░░░░ 3/8` progressli epiklar), Decisions, Memory (`bd memories`) va Templates (`bd formula list` va shablonlar); boʻsh Decisions, Memory va Templates yashiriladi (Decisions joriy filtrlar bilan sanaladi; oʻqilmagan varaq xatosi bilan qoladi).
- **Statuslar boʻyicha filtr** (`f`) va **koʻrinishni eslab qolish**: filtrlar va varaq har bir loyiha uchun saqlanadi.
- **Vazifa kartochkasi**: markdown tavsif, eslatmalar, spetsifikatsiya maydonlari (Spec, Design, Acceptance), ota, bolalar, blokerlar, bogʻliq vazifalar va izohlar; `1`–`9` havolalar boʻyicha oʻtadi.
- **Qidiruv** yozish jarayonida darhol filtrlaydi, kirill yozuvi ham.
- **Bloklangan vazifalar** qizil `⊘` bilan belgilanadi va vazifalar roʻyxati sarlavhasida sanaladi; `R` faqat ishga tayyorlarini qoldiradi.
- **Izohlar**: `m` — yozish, `Ctrl+S` — yuborish.
- **bd sozlamalari ekrani** (`s`): loyihaning `bd config` qiymatlarini oʻqish va har bir oʻzgarishni tasdiqlab oʻzgartirish.
- Bazasiz papkada **`bd init`** taklifi, xesh yoki ketma-ket ID bilan.
- **Navbat**: guruh vazifalari yoki epik tiketlari birma-bir, har biri yangi fon sessiyada; keyingisi — bd oldingisini yopgach.
- **Oʻz guruhlaringiz** spekalar ustida: `v` vazifalarni belgilaydi, `t` ularni guruhga qoʻyadi (bd yorligʻi `group:<nom>`), guruh Specs da progress va bajarilish tartibi bilan koʻrinadi; `bdv group` — xuddi shu buyruqlar qatoridan, agentlar uchun `--json` bilan; `bdv list --group …` vazifalarni guruh boʻyicha koʻrsatadi, `bdv skill install` esa Claude Code agentlariga ikkala buyruqdan foydalanishni oʻrgatadi.
- **Vazifani Claude Code ga yuborish**: `a` Claude Code sessiyalarini (barcha akkauntlar) koʻrsatadi va tanlanganiga `/implement <id>` ni yozadi yoki shu buyruq bilan yangi fon sessiyasini ishga tushiradi (`A`). Boshqa yopilmagan vazifalarni kutayotgan vazifa (`⊘`) yuborilmaydi: bdv avval nimani qilish kerakligini koʻrsatadi.
- ID, sarlavha, tavsif yoki butun kartochkani markdown koʻrinishida **nusxalash** (`y`, `Y`, `D`, `M`).
- **Tillar**: ingliz va rus interfeysi (`BDV_LANG`).
- Sichqoncha: gʻildirak va bosishlar, kichik oynalar uchun tor rejim, terminalning yorugʻ va qorongʻi mavzulari.

## Oʻrnatish

bdv hamma narsani `bd` CLI orqali oʻqiydi, shuning uchun avval [beads](https://github.com/steveyegge/beads) ni oʻrnating va `bd` `PATH` da ekanini tekshiring.

### Homebrew (macOS, Linux)

```sh
brew install nizom333/tap/bdv
```

Tap’da bdv macOS va Linux (amd64, arm64) uchun tayyor binar fayllar bilan Homebrew cask sifatida joylashgan. Yangilash: `brew upgrade bdv`.

### Scoop (Windows)

```powershell
scoop bucket add nizom333 https://github.com/nizom333/homebrew-tap
scoop install nizom333/bdv
```

### winget (Windows)

```powershell
winget install nizom333.bdv
```

Paket winget repozitoriyasiga yuborilgan ([microsoft/winget-pkgs#489168](https://github.com/microsoft/winget-pkgs/pull/489168)) va qabul qilingach mavjud bo'ladi. Ungacha Scoop'dan foydalaning.

### Debian, Ubuntu, Fedora, RHEL, Alpine

Tizimingiz uchun paketni [soʻnggi reliz](https://github.com/nizom333/bdv/releases/latest) dan yuklab oling. Fayl nomlari (`VERSION` boshidagi `v` siz, masalan `0.1.0`):

| Format | amd64 | arm64 |
|---|---|---|
| deb | `bdv_VERSION_amd64.deb` | `bdv_VERSION_arm64.deb` |
| rpm | `bdv-VERSION-1.x86_64.rpm` | `bdv-VERSION-1.aarch64.rpm` |
| apk | `bdv_VERSION_x86_64.apk` | `bdv_VERSION_aarch64.apk` |

```sh
VERSION=0.1.0
curl -LO "https://github.com/nizom333/bdv/releases/download/v${VERSION}/bdv_${VERSION}_amd64.deb"
sudo apt install "./bdv_${VERSION}_amd64.deb"                 # Debian, Ubuntu
# sudo dnf install "./bdv-${VERSION}-1.x86_64.rpm"            # Fedora, RHEL
# sudo apk add --allow-untrusted "./bdv_${VERSION}_x86_64.apk" # Alpine
```

### Arch Linux (AUR)

Tez orada: `bdv-bin` (`yay -S bdv-bin`). Hozircha relizdagi binar fayldan yoki `go install` dan foydalaning.

### Go

```sh
go install github.com/nizom333/bdv@latest
```

`bdv` fayli `$(go env GOPATH)/bin` ga tushadi; `bdv --version` modul versiyasini koʻrsatadi.

### Binar fayllar

Har bir [reliz](https://github.com/nizom333/bdv/releases) da macOS, Linux va Windows uchun amd64 va arm64 arxivlari bor: `bdv_VERSION_OS_ARCH.tar.gz` (Windows uchun `.zip`), masalan `bdv_0.1.0_darwin_arm64.tar.gz`, hamda `checksums.txt`:

```sh
sha256sum --ignore-missing -c checksums.txt   # macOS: shasum -a 256 --ignore-missing -c checksums.txt
tar xzf bdv_0.1.0_linux_amd64.tar.gz && sudo mv bdv /usr/local/bin/
```

### Manba koddan

Go kerak (versiyasi `go.mod` da).

```sh
git clone https://github.com/nizom333/bdv && cd bdv
make install                     # ~/.local/bin ga
make install PREFIX=/usr/local   # boshqa joyga
```

Agar `~/.local/bin` `PATH` da boʻlmasa, `~/.zshrc` ga `export PATH="$HOME/.local/bin:$PATH"` qatorini qoʻshing.

## Foydalanish

```sh
cd <loyiha> && bdv          # .beads joriy papkada va undan yuqorida qidiriladi ($HOME gacha)
bdv <id>                    # darhol vazifada ochish
bdv --db <yoʻl>             # aniq baza (bd dagi kabi)
bdv --help | --version
```

Odatiy sxema: Claude Code kabi sunʼiy intellekt agenti bitta terminalda beads vazifalari ustida ishlaydi, bdv esa boshqasida daraxtni koʻrsatadi — agentdan soʻramasdan nima jarayonda, nima bloklangan va nima tugaganini koʻrasiz.

### Bazasiz loyiha

Agar beads bazasi hali yoʻq boʻlsa (joriy papkada va undan yuqorida `.beads` yoʻq yoki `bd` `no beads database found` deb javob bersa), bdv chiqib ketmaydi, balki uni yaratishni taklif qiladi: `i` ni bosing, tasdiqlashda papka va prefiksni tekshiring, soʻng `y` — joriy papkada bd ning standart sozlamalari bilan oddiy `bd init` ishga tushadi (prefiks — papka nomi). Tasdiqlashda ID rejimi ham koʻrinadi, `IDs: hash (bd default)`; `c` uni `IDs: sequential 1, 2, 3` ga va qaytib almashtiradi. Ketma-ket ID tanlanganda muvaffaqiyatli `bd init` dan keyin `bd config set issue_id_mode counter` bajariladi; bu buyruq muvaffaqiyatsiz boʻlsa, uning xatosi koʻrsatiladi, daraxt esa baribir ochiladi, chunki baza allaqachon bor. Boshqa har qanday tugma bekor qiladi. Muvaffaqiyatdan keyin boʻsh daraxt ochiladi. `~/.beads` — loyiha emas, bd ning global maʼlumotlar papkasi, shuning uchun bu yerda baza hisoblanmaydi. Taklif faqat `--db`, `BEADS_DIR` va `BEADS_DB` berilmagan boʻlsa chiqadi, aks holda baza qayerda boʻlishi kerakligi noaniq.

Agar Dolt baza serveri toʻxtagan boʻlsa va bd uni oʻzi qayta ishga tushirmasa (`dolt circuit breaker is open: server appears down`: bir qator nosozliklardan keyin bd urinishni toʻxtatadi), bdv uni `bd --readonly dolt start` bilan oʻzi ishga tushiradi (bu maʼlumotni oʻzgartirmaydi: saqlagich ishlamaguncha har qanday bd oʻqishi serverni xuddi shunday koʻtaradi) va bd saqlagichi sovuguncha 10 soniyagacha yuklashni takrorlaydi: `starting the server`, soʻng `database server started`. Daraxtsiz (ishga tushganda) ekran nima boʻlganini aytadi: server qachon toʻxtagani va `.beads/dolt-server.log` dagi oxirgi xato, `bd dolt start` nima javob bergani, `d` esa serverni qayta ishga tushiradi. Daraxt ochiq boʻlsa, xuddi shu holat qatorida, `r` esa yana urinadi. bdv serverni bitta nosozlik uchun bir marta oʻzi ishga tushiradi: keyin, yuklash muvaffaqiyatli boʻlguncha, faqat `d` yoki `r`.

### Sozlamalar

`s` loyihaning bd sozlamalarini boʻlimlar boʻyicha ochadi: ID (prefiks, ID rejimi, xesh uzunliklari), statuslar va turlar (oʻz roʻyxatlari), vazifa yaratish (majburiy tavsif, tekshiruv, ichma-ichlik chuqurligi) va saqlash (Dolt avto-commit va avto-push, JSONL eksport, zaxira nusxalar, siqish). Qiymatlar `bd --readonly config list --json`, `bd --readonly config get <kalit> --json` va `bd --readonly types --json` orqali oʻqiladi; siz bermagan qiymat xira va `(default)` belgisi bilan koʻrsatiladi. `j k` tanlovni suradi, tanlangan sozlama tavsifi va uning `bd` kaliti — ekran pastida, `Esc` daraxtga qaytaradi.

`Enter` (yoki `Space`) tanlangan qiymatni oʻzgartiradi: ha/yoʻq va variantlar qator ostida roʻyxat ochadi (`j k` tanlash, `Enter` — `y` tasdiqlashga, `Esc` — bekor qilish), sonlar uchun diapazonni tekshiradigan maydon ochiladi, oʻz statuslari va turlari uchun esa muharrir ochiladi: `a` nom qoʻshadi (`a-z`, `0-9`, `_`), `x` (yoki `d`) tanlanganini oʻchiradi, `Enter` roʻyxatni saqlaydi; oʻrnatilgan statuslar va turlar koʻrinadi, lekin oʻchirilmaydi. `u` siz bergan qiymatni tiklaydi (`bd config unset`). Har bir oʻzgarish avval `<kalit>: <eski> → <yangi>` ni koʻrsatadi, xavfli kalitlar uchun ogohlantirish bilan (ID rejimi, Dolt avto-commit va avto-push, `error` tekshiruvi, vazifalar hali ishlatayotgan status yoki turni oʻchirish), va faqat `y` bilan bajariladi. ID prefiksi faqat oʻqish uchun: uni `bd rename-prefix` oʻzgartiradi. Maxfiy qiymatlar, `schema_version`, `db`, `actor`, `identity`, `sync.remote` va `federation.*` hech qachon koʻrsatilmaydi. `config.yaml` sozlamasi faqat `bd config get` uni fayl sozlamasi deb bildirsa (`location: config.yaml`) koʻrinadi; aks holda bu bd uni fayl sozlamasi deb hisoblamaydi va uni yozish bazada ishlatilmaydigan kalit qoldirardi, shuning uchun u yashirin (bd 0.59 da bu `export.auto`). Oʻz turlari har holda oʻqiladi. Agar baʼzi qiymatlar oʻqilmasa, qator nechtaligini aytadi, `r` ularni qayta oʻqiydi. bd bildirgan qiymatlar koʻrsatiladi, shuning uchun `BD_*` muhit oʻzgaruvchilari yoki global konfiguratsiya (`~/.config/bd/config.yaml`) loyiha faylidagini bekor qilishi mumkin. Boʻlimlarda belgilar bor, tanlangan sozlama tavsifi esa pastda bir joyda turadi, shuning uchun kursor yurganda roʻyxat siljimaydi.

### Claude Code sessiyalari

`a` tanlangan vazifa uchun oyna ochadi. Tepada vazifaning oʻzi (status belgisi, ID va sarlavha) va, agar bdv uni allaqachon yuborgan boʻlsa, qayerga: `↳ sessiya · band`. Pastda buyruq (standart `/implement <id>`) va **shu loyiha** sessiyalari: bitta **Yangi sessiya** qatori va papkasi loyiha ichida boʻlgan ochiq sessiyalar. Sessiyalar har bir akkauntning `claude agents --json` buyrugʻidan olinadi: `~/.claude` va `sessions/` ichki papkasi bor har bir `~/.claude-*` papka (`CLAUDE_CONFIG_DIR=~/.claude-x claude` sifatida ishga tushirilgan ikkinchi akkaunt).

Sessiya qatorida ortiqcha soʻz yoʻq: belgi holatni rang bilan koʻrsatadi (yashil `●` boʻsh, sariq `◐` band, kulrang `○` fon), keyin nom, akkaunt (faqat roʻyxatda turli akkauntlar sessiyalari boʻlsa), yetkazish usuli va bdv unga oxirgi yuborgan vazifa (shu vazifa ajratib koʻrsatiladi). Roʻyxat ostidagi qator holatni soʻz bilan aytadi va `Enter` nima qilishini koʻrsatadi.

- `Herdr`, `tmux`, `iTerm2`: bdv buyruqni sessiyaning kiritish maydoniga yozadi va Enter bosadi. Terminal sessiya jarayonining muhitidan aniqlanadi, hech narsani sozlash shart emas. Agar maydonda allaqachon matn boʻlsa yoki u koʻrinmasa (dialog ochiq), bdv yozmaydi: buyruqni nusxalaydi va sababini aytadi.
- `background` / `фон`: `Enter` buyruqni nusxalaydi va sessiyani `claude attach` orqali ochadi, `o` shunchaki ochadi.
- `Desktop`, `Ghostty`, `Terminal`, …: bdv yoza olmaydigan sessiya qayerda ishlayotgani (Claude Desktop va undan ochilgan sessiyalar yoki tmux, Herdr va iTerm2 siz terminal): `Enter` buyruqni nusxalaydi va qayerga qoʻyishni aytadi. Claude Desktop boshqa sessiyadan ochgan sessiyalar uning ostida daraxt koʻrinishida (`├`, `└`) turadi, xuddi Desktop dagidek; bu bogʻlanishni bdv Desktop sessiya fayllaridan oʻqiydi (`~/Library/Application Support/Claude/claude-code-sessions/`), chunki `claude agents` uni bermaydi.

Roʻyxatga loyiha papkasi va uning ichki papkalari (worktree, ichki paketlar) kiradi. `c` istalgan qatorda buyruqni nusxalaydi. `o` fon sessiyasini (`claude attach`, orqaga — `Ctrl+Z`) yoki Herdr terminalidagi sessiyani (`hc attach`, orqaga — `Ctrl+\`) toʻgʻridan-toʻgʻri bdv terminalida ochadi. Sichqoncha ham ishlaydi: gʻildirak tanlovni suradi, bosish qatorni tanlaydi, unga ikkinchi bosish yuboradi.

**Yangi sessiya** qatorida `Enter` (yoki istalgan qatorda `n`) loyiha papkasida `claude --bg -n <id> "<buyruq>"` ni ishga tushiradi; akkaunt shu qatorda `← main →` koʻrinishida turadi, `←` `→` uni almashtiradi. Xabar yangi sessiyani ochish uchun `o` ni taklif qiladi. `A` xuddi shuni darhol, oxirgi marta tanlangan akkaunt bilan qiladi.

Boshqa yopilmagan vazifalarni kutayotgan vazifa (`⊘`: bd `blocks` bogʻlanishlari yoki kutayotgan ota epik) agentga faqat ulardan keyin beriladi: undagi `a` va `A` sessiyalar oʻrniga **Do these first** oynasini ochadi. Unda nimadan boshlash kerakligi: blokerlar, oʻzi ham kutayotgan bloker oʻrniga esa uning blokerlari — hech narsani kutmaydigan vazifalargacha; muhimrogʻi yuqorida; allaqachon ishdagi kutayotgan bloker ham roʻyxatda. Epik kutayotganda uning tiketlari ham kutadi: epik navbatini `a` bilan boshlab boʻlmaydi, guruh navbati esa bunday tiketlarni `⊘` bilan belgilaydi va avval qolgan tayyor vazifalarni bajaradi; faqat kutayotganlari qolganda pauzaga turadi (`open tasks wait on blockers`), epik blokerlari bajarilgach `Space` uni davom ettiradi. Tayyor vazifada (`▶`) `Enter` uni tanlaydi va birinchisini qanday soʻragan boʻlsangiz, shunday ishga tushiradi: `a` — sessiyalar oynasi, `A` — darhol yangi sessiya. Ishdagi vazifada `Enter` (yoki `o`) bdv uni yuborgan va hali tirik sessiyani ochadi (sessiyalar roʻyxati kelguncha oyna `looking for sessions…` deb yozadi), aks holda `Enter` vazifaga oʻtadi. bdv chetlab oʻtib ishga tushirmaydi: bogʻlanish ortiqcha boʻlsa, uni bd da olib tashlang (`bd dep remove`).

`e` shablonni shu yuborish uchun oʻzgartiradi (`{id}`, `{short}`, `{title}`); tahrir paytida `Ctrl+S` uni standart sifatida saqlaydi.

Epik — bu speka (`/to-spec` spekani epik tavsifiga yozadi, `/to-tickets` tiketlarni uning bolalari qiladi), shuning uchun epik uchun buyruq `/implement-spec <id>`; uning shabloni agent sozlamalarida alohida. bdv epikni yopmaydi: `bd epic close-eligible` barcha tiketlari yopilgan epiklarni yopadi.

**Progress.** bdv vazifa uchun ochadigan yangi sessiya (`A`, **Yangi sessiya**, navbat) `claude --append-system-prompt` orqali qisqa qoidani ham oladi, shuning uchun buyruqning oʻzi `/implement <id>` boʻlib qoladi: ishdan oldin agent vazifani 3–6 qadamga boʻladi va ularni `bd update <id> --set-metadata progress_total=N --set-metadata progress_done=K --set-metadata progress_step="…"` bilan yozadi, har bir qadamdan keyin `progress_done` ni oshiradi. Bu `bd update` ni u baribir ishga tushiradigan shell buyrugʻi oldiga qoʻyadi (`bd update …; <buyruq>`), shuning uchun alohida yurish talab qilinmaydi, yozuv muvaffaqiyatsiz boʻlsa ham buyruq toʻxtamaydi. bdv bajarilgan qadamlar ulushini koʻrsatadi: vazifa qatorining oʻng tomonida `60%`, kartochkada `Progress` / `Прогресс` maydoni (`█████░░░ 3/5 · 60% · tests`) va navbat oynasida joriy vazifa foizi. Rejasi yoʻq yoki yopilgan vazifada hech narsa koʻrinmaydi. Epik bu qoidani olmaydi (uning progressi — tiketlari), allaqachon ochiq sessiyaga yuborish esa uni oʻzgartirmaydi. Agent sozlamalaridagi `progress` / `прогресс` bandi qoidani oʻchiradi.

Yuborish yoki ishga tushirishdan keyin vazifa kartochkasida **Session** / **Сессия** qatori chiqadi: sessiya nomi, akkaunt va u boʻsh, band yoki yopilganmi (shu akkauntning `claude agents --json` i, 10 soniyada bir martadan koʻp emas). bdv vazifalarni qayerga yuborganini har bir loyiha uchun alohida faylda eslab qoladi, `~/.local/state/bdv/projects/<papka>-<xesh>.json` (`$XDG_STATE_HOME/bdv/projects/`): git ga commit qilinadigan `.beads` da emas va bitta umumiy faylda ham emas, shuning uchun turli loyihalardagi bdv hech qachon bitta faylga yozmaydi. Vazifani oʻzgartirmaydi; qoʻlda yozilgan buyruq koʻrinmaydi.

Oynada `s` agent sozlamalarini ochadi: standart va epiklar uchun buyruqlar, progress qoidasi (`on`/`off`) hamda akkauntlar — `Enter` toʻgʻridan-toʻgʻri qatorda tahrirlaydi (`progress` da almashtiradi), `Space` akkauntni yashiradi yoki koʻrsatadi. Hammasi darhol `~/.config/bdv/config.json` ga (`$XDG_CONFIG_HOME/bdv/config.json`) saqlanadi; u yerda `agent.accounts` ga akkaunt papkasini qoʻlda qoʻshish ham mumkin (`{"name": "work", "dir": "~/claude-work"}`). Interfeys inglizcha yoki ruscha, shuning uchun ekrandagi soʻzlar shu tillarda.

### Oʻz guruhlaringiz

Guruh — spekalar ustidagi vazifalar toʻplami: reliz, sprint, «jumagacha qilish». bdv uni bd yorligʻi `group:<nom>` sifatida saqlaydi, shuning uchun guruhni `bd` (`bd list --label group:reliz-1`), agentlar va hamkasblar ham koʻradi, vazifa esa bir nechta guruhda boʻlishi mumkin.

`v` vazifani belgilaydi (birinchi ustunda `▌`) va keyingisiga oʻtadi, `Shift+↑`/`Shift+↓` ketma-ket belgilaydi, `Esc` belgilarni olib tashlaydi. `t` belgilanganlarni (yoki tanlanganini) guruhga qoʻshadi: pastdagi qator mavjud guruhlarni koʻrsatadi, `Tab` nomni toʻldiradi, `Enter` yozadi — bitta `bd label add` chaqiruvi. `T` guruhdan olib tashlaydi; vazifa bitta guruhda boʻlsa, uning nomi oldindan qoʻyilgan. Nom — harflar, raqamlar va `- _ . /`.

Specs varagʻida guruhlar epiklardan oldin turadi: `○ # reliz-1  ███░░░░░ 3/8`. Guruh kartochkasi spekanikidek: progress, holatlar xulosasi va bajarilish tartibidagi vazifalar strelkalar, `⊘ kutadi` va `▶ tayyor` bilan; guruhdan tashqaridagi blokerni kutayotgan vazifa tayyor emas.

Buyruqlar qatoridan (oʻzingiz va agentlar uchun; `--json` — tahlil qilinadigan chiqish):

```text
bdv group                          guruhlar: progress va keyingi vazifa
bdv group show <guruh|epik>        bajarilish tartibidagi vazifalar
bdv group next <guruh|epik>        olish mumkin boʻlgan birinchi vazifa ID si (kod 1 — yoʻq)
bdv group add <guruh> <id>...      qoʻshish: id lar boʻsh joy, vergul yoki --ids a,b bilan; prefikssiz qisqa id ham boʻladi
bdv group remove <guruh> <id>...   guruhdan olib tashlash
bdv group delete <guruh>           guruhni tarqatish
```

Filtrlar bilan barcha vazifalar: `bdv list`. Odatda u yopilmagan vazifalarni holat, ustuvorlik va sana boʻyicha koʻrsatadi, har birining guruhlari va blokerlari bilan. Filtrlar birlashadi: `--group a,b` (shu guruhlar vazifalari), `--no-group` (guruhsiz), `--epic <id>` (epikning bevosita bolalari), `--status s,…`, `--all` (yopilganlari ham), `--ready` (olish mumkin), `--type`, `-q <matn>`. `--json` bilan har bir vazifada `groups`, `ready`, `waits` va `parent` bor. Flaglar va misollar — `bdv list --help` va `bdv group --help` da.

Claude Code agentlari bu buyruqlarni «guruhla» yoki «relizda nima qoldi» deganingizda oʻzlari chaqirishi uchun skillni oʻrnating: `bdv skill install` `skills/bdv/SKILL.md` ni barcha akkauntlaringizga yozadi, `bdv skill install --dir .claude` — faqat loyihaga. Skill qisqa: u agentga bdv ni qachon chaqirishni aytadi, flaglarni esa agent `--help` dan oladi.

### Navbat

Navbat guruh vazifalarini yoki epik tiketlarini birma-bir, har birini yangi fon Claude Code sessiyasida bajaradi. Specs varagʻida guruhda `a` (epikda — agent oynasidagi **Queue of tickets** / **Очередь по тикетам** qatori) navbat oynasini ochadi: bajarilish tartibi (`▶` — birinchi tayyori), buyruq va akkaunt (`←` `→`). `Enter` ishga tushiradi.

bdv birinchi tayyor vazifani oladi va navbat buyrugʻi bilan `claude --bg` ni ishga tushiradi. Standart buyruq: `/implement {id} — when done: code review, commit, then bd close {id}`: sessiya vazifani bajaradi, revyu va commit qiladi va uni bd da oʻzi yopadi. `e` bu safar uchun buyruqni oʻzgartiradi, tahrir paytida `Ctrl+S` uni standart qilib saqlaydi. Keyingi vazifa bd oldingisini yopgach va uning sessiyasi ishlamay qolgach boshlanadi, shuning uchun ikki sessiya repozitoriyni bir vaqtda oʻzgartirmaydi.

Yuqori qatorda navbat holati: `▶ queue # reliz-1 2/7`, sessiya ruxsat yoki javob kutsa — `waits for you`. Navbat toʻxtab turadi (`⏸`) va sababini aytadi, agar:

- sessiya tugadi, vazifa esa ochiq qoldi;
- barcha ochiq vazifalar blokerlarni kutyapti;
- sessiya ishga tushmadi;
- guruh yoki epik yoʻq boʻlib qoldi.

Navbat oynasida `Space` toʻxtatadi yoki davom ettiradi, `o` joriy vazifa sessiyasini ochadi, `x` keyin `y` navbatni toʻxtatadi (sessiyaga tegmaydi).

Navbatni bdv boshqaradi, shuning uchun u ochiq turishi kerak. Holati `~/.local/state/bdv/projects/<papka>-<xesh>.queue.json` da saqlanadi: bdv yopilsa, keyingi ishga tushishda navbat «bdv yopilgan edi» pauzasida boʻladi va `Space` uni davom ettiradi. Shu loyihadagi ikkinchi bdv navbatni faqat koʻrsatadi. Loyihada bir vaqtda bitta navbat.

### Varaqlar

`[` va `]` varaqlarni aylana boʻylab almashtiradi: `Tasks  Specs N  Decisions N  Memory N  Templates N  Sessions N`. Faol varaq ajratib koʻrsatiladi. Decisions, Memory va Templates faqat ichida biror narsa boʻlsa koʻrinadi (ochiq varaq boʻshab qolsa ham yoʻqolmaydi); Sessions `claude` oʻrnatilgan boʻlsa bor. Har bir varaq oʻz tanlovi, aylantirish holati va qidiruvini eslab qoladi; daraxtning ochilgan shoxlari va guruhlari oʻz holicha qoladi. `Tab`, kartochkani aylantirish, nusxalash, izohlar va `1`–`9` hamma joyda bir xil ishlaydi; `R`, `p` va `e` faqat Tasks da, `c`, `f` va `/` esa Tasks, Specs va Decisions da ishlaydi. Holat qatorida joriy varaqning tugmalari koʻrsatiladi.

```text
╭─ ◆ Specs (2) ─────────────────────────╮╭─ demo-app-k3f ──────────────────────────────────────────────╮
│ ◐ k3f Checkout flow       ██░░░░░░ 1/4││ Checkout flow                                               │
│ ○ p7a Product search      ░░░░░░░░ 0/2││  IN PROGRESS   P1 · high  [epic]  ██░░░░░░ 1/4              │
```

- **Tasks** — yuqorida tasvirlangan daraxt. Ichki vazifalar ota vazifadan daraxt chiziqlarida osilib turadi (`├──`, oxirgisida `└──`, pastda yana bolalari bor ota ostida `│`); yuqori darajadagi vazifalarda chiziq yoʻq. Tanlangan vazifaga olib boruvchi chiziqlar matn rangida, qolganlari kulrang: chuqur shoxda qayerdaligingiz koʻrinadi.
- **Specs** — shablonlardan (`template` belgili epiklardan) tashqari epiklar: to-spec koʻnikmasi spetsifikatsiyani shunday eʼlon qiladi — spetsifikatsiya epik tavsifida, tiketlar uning bolalari. Har bir qatorda status belgisi, ID, sarlavha va bevosita bolalar boʻyicha progress bor, `███░░░░░ 3/8` (hammasidan yopilganlari; hodisa yozuvlari hisobga olinmaydi). Kartochka tavsifni toʻliq, chiplar orasida progressni va bajarilish tartibidagi barcha tiketlar bilan `Tickets` boʻlimini koʻrsatadi: tiket oxirgi tugaydigan blokeri ostida, strelka bilan (`├→`, `└→`) turadi; uning boshqa ochiq blokerlari oʻngda (`⊘ waits e.3`), boshlanmagan va ochiq blokeri yoʻq tiket `▶ ready` bilan belgilanadi. `1`–`9` Tasks ga oʻtib, oʻsha tiketni tanlaydi. Ustuvorlik guruhlari bu yerda ishlamaydi.
- **Decisions** — `decision` turidagi vazifalar (`bd create -t decision`): nega aynan shunday qilingani. Oddiy kartochka bilan tekis roʻyxat.
- **Memory** — bd agentlar uchun saqlaydigan eslatmalar (`bd remember`, `bd memories`): chapda kalit, oʻngda markdown matn.
- **Sessions** / **Сессии** — shu loyihaning Claude Code sessiyalari, agent oynasidagidek (Desktop ning ichki sessiyalari daraxt koʻrinishida), hamda bdv vazifa yuborgan yopilgan sessiyalar. Qatorda holat belgisi, nom, bdv unga oxirgi yuborgan vazifa va sessiya qayerda ishlayotgani. Kartochka: holat, akkaunt, papka, sessiya id si, ishga tushgan vaqt, bdv yuborgan vazifalar (`1`–`9` ularni ochadi) va sessiyani boshqa terminalda ochish buyrugʻi (`cd … && claude --resume <id>`). `o` uni shu yerda ochadi (fon — `claude attach`, Herdr — `hc attach`) yoki shu buyruqni nusxalaydi, `c` nusxalaydi, `x` `y` dan keyin sessiyani toʻxtatadi (fon — `claude stop` va `claude rm`, terminalda — jarayoniga SIGTERM: yozishma saqlanadi, `--resume` uni qaytaradi; Claude Desktop sessiyalari Desktop da toʻxtatiladi) yoki yopilganini unutadi, `r` qayta oʻqiydi.
- **Templates** — bd tayyor vazifalar toʻplamini yaratadigan andozalar: formulalar (`bd formula list`) va shablonlar (`template` belgili epiklar va `bd list --include-templates` dagi bd shablon molekulalari). Chapda nomlar, oʻngda tavsif. bdv formulalarni hech qachon ishga tushirmaydi.

Memory va Templates `bd --readonly memories --json`, `bd --readonly formula list --json` va `bd --readonly list --include-templates --flat --json --all -n 0` orqali ishga tushganda fonda (varaqlarni koʻrsatish kerakmi — shundan bilinadi), varaqning oʻzida `r` bosilganda va Tasks, Specs, Decisions da `r` bosilganda oʻqiladi. Oʻqish xatosi panelda koʻrsatiladi; qolgan varaqlar ishlashda davom etadi.

### Filtrlar va koʻrinish

`f` statuslar oynasini ochadi: bd ning oʻrnatilgan statuslari va loyihaning oʻz statuslari (`status.custom` va vazifalardagi har qanday status), belgilash katakchalari bilan. `Space` status vazifalarini koʻrsatadi yoki yashiradi (oyna ostidagi daraxt darhol oʻzgaradi), `a` hammasini koʻrsatadi, `Esc` (yoki yana oynaning oʻz tugmasi — oʻzgartirmagan boʻlsangiz `f`) yopadi. `closed` qatori `c` bilan bir xil. Yashirilgan statuslar holat qatorida sanaladi (`hiding blocked, deferred`); ochiq bolalari bor yashirin statusli vazifa daraxtda kontekst sifatida qoladi, `c` dagi yopilgan vazifa kabi.

```text
╭─ ◆ Statuses ───────────────────────────────────╮
│                                                │
│  [x] ○ open                                    │
│  [ ] ◐ in_progress                             │
│  [x] ● blocked                                 │
│  [x] ❄ deferred                                │
│  [ ] ✓ closed                                  │
│                                                │
│  Space show/hide  a all  Esc close             │
╰────────────────────────────────────────────────╯
```

Koʻrinish har bir loyiha uchun eslab qolinadi: yashirilgan statuslar, `c`, `e`, `p`, `R` va ochiq varaq. Qidiruv va kursor saqlanmaydi. Fayl — `~/.local/state/bdv/projects/<papka>-<xesh>.view.json` (`$XDG_STATE_HOME`), yuborish yozuvlari yonida: har loyihaniki alohida, shuning uchun turli loyihalardagi bdv bir faylga yozmaydi; koʻrinish har oʻzgarganda vaqtinchalik fayl orqali yoziladi. Buzilgan fayl jimgina standart koʻrinish bilan almashtiriladi. Ishga tushganda bdv papkasi endi yoʻq loyihalarning koʻrinish fayllarini oʻchiradi. `bdv <id>` doim Tasks ni ochadi. U va `1`–`9` havolalari vazifani filtrlar yashirsa ham (yopilgan, hodisa, yashirin status, tayyor emas) koʻrsatadi, filtrlarning oʻzini oʻzgartirmaydi.

## Tugmalar

| Qayerda | Tugmalar |
|---|---|
| Daraxt | `↑↓`/`j k` harakat · `→`/`l` ochish · `←`/`h` yopish yoki otaga oʻtish · `Enter`/`Space` ochish yoki yopish · `g`/`G` boshiga yoki oxiriga |
| Kartochka | `↑↓`/`j k` aylantirish · `PgUp`/`PgDn` sahifa · `1`–`9` havola boʻyicha oʻtish (istalgan fokusdan; Specs va Decisions dan Tasks ni ochadi) |
| Qidiruv | `/` ochish · yozish darhol filtrlaydi · `Enter` qadash · `Esc` tozalash |
| Izoh | `m` tanlangan vazifaga izoh yozish · `Ctrl+S` yuborish · `Esc` yopish, qoralama saqlanadi |
| Agent | `a` vazifani Claude Code sessiyasiga yuborish · `A` darhol yangi sessiya · oynada: `Enter` yuborish · `c` nusxalash · `n` yangi sessiya · `←` `→` yangi sessiya akkaunti · `o` ochish · `e` buyruq · `s` sozlamalar · `r` yangilash · `Esc` yopish |
| Navbat | guruhda `a` (Specs da) yoki epik agent oynasida **Queue of tickets** · `Enter` boshlash · `←` `→` akkaunt · `e` buyruq · `Space` pauza yoki davom · `o` sessiya · `x` keyin `y` toʻxtatish · `Esc` yopish |
| Guruhlar | `v` vazifani belgilash · `Shift+↑↓` ketma-ket belgilash · `t` guruhga · `T` guruhdan olib tashlash · `Tab` nomni toʻldirish · `Esc` belgilarni olib tashlash |
| Hamma joyda | `Tab` fokus · `[`/`]` varaqlar · `r` yangilash (Memory va Templates da — varaqni qayta oʻqish) · `c` yopilganlar · `f` statuslar · `e` hodisalar · `p` ustuvorlik guruhlari · `R` faqat tayyorlar · `s` bd sozlamalari · `?` yordam · `q`/`Ctrl+C` chiqish |
| Sozlamalar | `s` ochish · `j k` harakat · `Enter`/`Space` oʻzgartirish · `u` standartga qaytarish · `y` tasdiqlash · `Tab` bdv sozlamalari · `Esc` daraxtga qaytish |
| Nusxalash | `y` ID · `Y` sarlavha · `D` tavsif (xom markdown) · `M` kartochka markdown koʻrinishida (sarlavha, ID, status, ustuvorlik, tur, tavsif, eslatmalar) · `C` agent buyrugʻi (`/implement <id>`, epik uchun `/implement-spec <id>`) |
| Sichqoncha | gʻildirak tanlovni suradi (yoki roʻyxatni aylantiradi: sozlamalar) va kartochkani aylantiradi · bosish vazifani tanlaydi, ikkinchi bosish — `Enter` · `S` sichqonchani ushlashni oʻchiradi va yoqadi |
| Kartochkasiz, tor rejim | `z` kartochkani yashirish yoki koʻrsatish (daraxt butun ekranda; 80 ustundan tor boʻlsa doim shunday) · `Enter` kartochkani ochish · `Esc` daraxtga qaytish |
| Bazasiz | `i` `bd init` ni taklif qilish · `c` ID ni almashtirish: xesh yoki ketma-ket · `y` ishga tushirish · `r` qayta urinish · `q` chiqish |
| Baza serveri toʻxtagan | bdv `bd dolt start` ni oʻzi ishga tushiradi · `d` qayta ishga tushirish · `r` qayta urinish (daraxt ochiq boʻlsa — qayta ishga tushirish) · `q` chiqish |

Tugmalar rus klaviatura tartibida ham ishlaydi: matn maydonlaridan tashqarida bdv kirill harfini xuddi shu joydagi tugma deb oʻqiydi (`ь` — `m`, `ф` — `a`), `,` va `.` (u yerda `?` va `/` tugmalari) yordam va qidiruvni ochadi.

`?` xuddi shu roʻyxatni bdv ichida koʻrsatadi, `bdv --help` uni chop etadi — ikkalasi ham oʻz tugmalaringiz bilan.

`C` tanlangan vazifa uchun agent oynasi yuboradigan buyruqni agent shablonlari boʻyicha nusxalaydi (`/implement <id>`, epik uchun `/implement-spec <id>`; shablonlar agent oynasida `s` bilan oʻzgartiriladi): uni istalgan Claude Code sessiyasiga qoʻyish mumkin.

### bdv sozlamalari: interfeys va tugmalar

Sozlamalar ekranining (`s`) tepasida ikki varaq bor: **bd · project …** (shu loyihaning bd sozlamalari) va **bdv · all projects**; `Tab` ular orasida almashtiradi. bdv sozlamalarida ikki boʻlim. **Interfeys**: til (tizim boʻyicha, English, Русский — darhol oʻzgaradi) vazifa kartochkasi qayerda (roʻyxat oʻngida yoki ostida; tor oynada baribir bitta panel), roʻyxat ustida sichqoncha gʻildiragi nima qiladi (tanlovni suradi — standart — yoki tanlovga tegmasdan roʻyxatni aylantiradi) va ranglar: Terminal (standart — terminalning oʻz palitrasi, foniga qarab yorugʻ yoki qorongʻi), Nord, Gruvbox, Solarized yoki Dracula — roʻyxatda namunalari bilan, darhol qoʻllanadi. `Enter` qator ostida variantlar roʻyxatini ochadi, `j k` tanlaydi, `Enter` qoʻyadi, `u` standartni qaytaradi. **Tugmalar**: asosiy ekran amallari — nusxalash, `c` `f` `e` `p` `R` filtrlari, varaqlar, qidiruv, yangilash, izoh, agent, guruhlar, sichqoncha va kartochka. Qatorda `Enter` yangi tugmani kutadi va darhol saqlaydi; `u` standartni qaytaradi. Band tugmani bdv bermaydi va kimniki ekanini aytadi (`y is taken: copy ID`). Navigatsiya (strelkalar, `j k h l g G`, PgUp/PgDn), `Enter`, `Space`, `Esc`, `Tab`, `1`–`9`, `Shift+↑↓`, `Ctrl+C`, `?` `s` `q`, shuningdek Sessions varaqidagi `x` (Sessions varaqida sessiyani toʻxtatish) oʻzgarmaydi, `c` esa faqat «yopilgan vazifalar» ga berilishi mumkin (Sessions varaqida u sessiya buyrugʻini nusxalaydi): yordam, sozlamalar va chiqish doim joyida; oynalar ichidagi tugmalar (agent, navbat, statuslar, sozlamalar) ham oʻz holicha. Amalga yangi tugma berilgach, eskisi hech narsa qilmaydi. Yordam, holat qatori va boʻsh panel maslahatlari sizning tugmalaringizni koʻrsatadi. Tugmalar barcha loyihalar uchun umumiy va `~/.config/bdv/config.json` da, faqat standartdan farqlari bilan saqlanadi:

```json
{ "keys": { "copy_command": "K", "toggle_closed": "H" } }
```

Nomaʼlum amal, band yoki ruxsat etilmagan tugma oʻtkazib yuboriladi va bdv ishga tushganda ularni holat qatorida aytadi.

Sichqoncha gʻildiragi kursor ostidagi panelga taʼsir qiladi: roʻyxat ustida u tanlovni suradi va kartochka unga ergashadi, kartochka ustida — kartochkani aylantiradi. bdv sozlamalarida «Mouse wheel: scrolls the list» tanlansa, gʻildirak buning oʻrniga roʻyxatni aylantiradi, tanlov va kartochkaga tegmaydi; keyingi tugma roʻyxatni tanlovga qaytaradi. Vazifani bosish uni tanlaydi va kartochkasini ochadi; tanlangan vazifani ikkinchi bosish `Enter` kabi ishlaydi (ochadi yoki yigʻadi; tor oynada kartochkani ochadi). Roʻyxatdan tashqaridagi bosishlar hech narsa qilmaydi.

Vazifa oʻzi yopilmagan boʻlsa va yopilmagan vazifaga `blocks` bogʻliqligi boʻlsa, u kutmoqda (bloklangan) hisoblanadi; `bd list` da yoʻq bloker ochiq deb hisoblanadi. Kutayotgan epik (yoki istalgan kutayotgan ota vazifa) ichidagi vazifa ham kutadi — `bd ready` va `bd blocked` dagidek: unda `⊘` boʻladi, kartochkasi `⊘ waits together with X: it waits for other tasks` deb yozadi (X — oʻz blokerlari ushlab turgan ajdod), spek tiketlarida, `bdv group show` va `bdv list` da `⊘ waits X` (oʻsha X), navbat oynasida esa `⊘` turadi. Yopilgan vazifa blokerlari qanday boʻlmasin, hech qachon kutmaydi. Kutayotgan vazifalarning daraxtda sarlavhasi oldida qizil `⊘` boʻladi, vazifalar roʻyxati sarlavhasiga `⊘ N waiting` qoʻshiladi (joriy `c`/`e` holatida koʻrinadigan vazifalar boʻyicha), kartochkada esa kartochka maydonlari ostida `⊘ waiting on N open blockers` yoziladi. `R` faqat ishga tayyor (bloklanmagan) vazifalarni qoldiradi; tayyor vazifalarning otalari xira kontekst sifatida qoladi. Filtr qidiruv, guruhlar va `c`/`e` bilan birga ishlaydi, holat qatorida `ready` chiqadi. Roʻyxatda bloklangan vazifalar blokerlari ostiga joylanmaydi: bogʻlanishlar kartochkaning `Blocked by`/`Blocks` boʻlimlarida koʻrsatiladi. `Blocks` — shu vazifani bevosita yoki zanjir boʻylab kutayotgan barcha vazifalar daraxti, ularni bajarish mumkin boʻlgan tartibda (spek tiketlari kabi): har biri daraxtdagi eng oxirida tugaydigan bloker ostida, tepada faqat u ushlab turganlar, yana nimani kutishi `⊘ waits X` bilan. Ustuvorlik `blocks` orqali oʻtmaydi: P1 vazifa P3 vazifalarni bloklashi mumkin, har biri oʻz ustuvorlik guruhida qoladi.

Ustuvorlik — bd dagi 0 dan 4 gacha son, 0 — eng shoshilinchi: P0 critical, P1 high, P2 medium (bd da standart), P3 low, P4 backlog. bdv sozlamalaridagi «Priority» (`s` → `Tab`) uni qanday koʻrsatishni tanlaydi: kod va soʻz (standart: roʻyxat qatorlarida `P1`, guruh sarlavhalari va kartochkaning Priority maydonida `P1 · high`), soʻzlar (`high`; roʻyxat qatorlarida bir xil kenglikdagi qisqalari: `crit`, `high`, `med`, `low`, `later`), signal darajasi kabi belgilar (`▮▮▮▯`, P0 da toʻla) yoki faqat kod (`P1`, avvalgidek). Kartochkani nusxalash (`M`), `bdv list` va `bdv group` har doim `P1` yozadi: ularni agentlar va bd oʻqiydi.

Kartochka sarlavhani, uning ostida ikki ustunda imzoli maydonlarni (status va ustuvorlik, tur va ijrochi, belgilar, yaratilgan va yangilangan, yopilgan; tor kartochkada bir ustunda), soʻng mazmuni bor boʻlimlarni koʻrsatadi: `Description`, `Notes` va `bd show` dagi spetsifikatsiya maydonlari — `Spec` (`--spec-id` yoʻli yoki havolasi), `Design` va `Acceptance` (markdown), — ulardan keyin `Parent`, `Children`, `Blocked by`, `Blocks`, `Related` va `Comments`. Boʻlim nomlari barcha tillarda inglizcha qoladi. Tavsif yoki eslatmalardagi `a. | b. | c.` koʻrinishidagi qator (agentlar eslatmalarni koʻpincha shunday yozadi) roʻyxat sifatida koʻrsatiladi; markdown jadvallari jadval boʻlib qoladi.

Ustuvorlik guruhlari (`p`) ildiz vazifalarni `P0`…`P4` sarlavhalari ostiga yigʻadi. Sarlavha tanlanganda kartochka guruhdagi vazifalar sonini, statuslar boʻyicha xulosani va daraxt tartibida `[n] belgi id  sarlavha` koʻrinishidagi roʻyxat bilan `Tasks` boʻlimini koʻrsatadi (qizil `⊘` kutayotganlarini belgilaydi); roʻyxat `c`, `e`, `R` va qidiruvga moslashadi, `1`–`9` dastlabki toʻqqiztasiga oʻtadi.

Nusxalash matnni `bd` uni qanday saqlasa, shunday — markdown bilan birga — almashish buferiga qoʻyadi; faqat boshqaruv belgilari olib tashlanadi. Oʻng yuqori burchakda 3 soniyaga yashil ramkali kichik oyna chiqadi va nima nusxalanganini aytadi (`✓ copied ID: …`, `copied title`, `copied description`, `copied card`); u tugmalarni olmaydi. Boshqa nusxalashlar (agent oynasidan buyruq, Sessions varagʻida sessiya buyrugʻi) ham shu oynani koʻrsatadi. `nothing to copy` (tavsif boʻsh yoki guruh sarlavhasi tanlangan) va nusxalash xatosi (qizil) holat qatorida qoladi.

bdv sichqonchani ushlab turganda matnni belgilash uchun Shift ni bosib torting (Ghostty, iTerm2) yoki Fn ni bosib torting (Terminal.app). Yoki sichqonchani ushlashni oʻchirish uchun `S` ni bosing: terminalning oddiy belgilashi ishlaydi, gʻildirak endi panellarni aylantirmaydi, holat qatorida esa `S` ni yana bosmaguningizcha `mouse off` turadi. Ushlash oʻchiq paytda bdv terminalning alternate scroll rejimini (DECSET 1007) ham oʻchiradi, shunda gʻildirak kursorni suradigan strelkalarga aylanmaydi; u keyingi `S` da va chiqishda qayta yoqiladi.

## Sozlash va til

bdv ning oʻz konfiguratsiya fayli yoʻq. Bazani u `bd` kabi qidiradi: `--db <yoʻl>`, keyin `BEADS_DIR` / `BEADS_DB`, keyin joriy papkada va undan yuqorida `.beads`. Loyiha sozlamalari bd da saqlanadi va sozlamalar ekranidan (`s`) oʻzgartiriladi.

Interfeys standart holda inglizcha. Lokal `ru` bilan boshlansa, rus tiliga oʻtadi: `LC_ALL`, `LC_MESSAGES`, `LANG` dan birinchi boʻsh boʻlmagani olinadi. bdv sozlamalarida tanlangan til (`~/.config/bdv/config.json` dagi `ui.lang`) lokaldan ustun; `BDV_LANG=en` yoki `BDV_LANG=ru` ikkalasidan ham ustun.

```sh
BDV_LANG=ru bdv
```

## Nega bv emas?

[beads_viewer](https://github.com/Dicklesworthstone/beads_viewer) (`bv`) — beads uchun ajoyib va imkoniyatlarga boy koʻruvchi, graf tahlili va bdv’da hech qachon boʻlmaydigan darajada koʻp koʻrinishlarga ega. Agar ular sizga kerak boʻlsa — bv ni tanlang. bdv kichikroq maqsadni koʻzlaydi: bitta ekran, daraxt va kartochka, tez ishga tushish va yuqorida sanab oʻtilgan bir nechta tasdiqlanadigan yozuvlardan tashqari `bd` maʼlumotlariga qatʼiy faqat oʻqish uchun qarash. Uning joyi — agent yonidagi qoʻshni panelda, xalaqit bermasdan. Ikkalasi bemalol birga ishlaydi.

## Hissa qoʻshish

Xato haqidagi xabarlar, gʻoyalar va pull request’lar mamnuniyat bilan qabul qilinadi. Qanday yigʻish, tekshirish va oʻzgarishlarni yuborish — [CONTRIBUTING.md](CONTRIBUTING.md) da.

## Litsenziya

[MIT](LICENSE)

// Пакет app — Bubble Tea модель bdv: дерево задач слева, карточка справа, статус-строка внизу.
package app

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/nizom333/bdv/internal/agent"
	"github.com/nizom333/bdv/internal/bd"
	"github.com/nizom333/bdv/internal/card"
	"github.com/nizom333/bdv/internal/clip"
	"github.com/nizom333/bdv/internal/i18n"
	"github.com/nizom333/bdv/internal/keymap"
	"github.com/nizom333/bdv/internal/prefs"
	"github.com/nizom333/bdv/internal/queue"
	"github.com/nizom333/bdv/internal/theme"
	"github.com/nizom333/bdv/internal/tree"
	"github.com/nizom333/bdv/internal/view"
)

// Source — источник данных; в проде это bd.Client.
type Source interface {
	List(ctx context.Context) ([]bd.Issue, error)
	Show(ctx context.Context, id string) (bd.Detail, error)
	Comments(ctx context.Context, id string) ([]bd.Comment, error)
	// AddComment — запись: bd comments add.
	AddComment(ctx context.Context, id, text string) error
	// Init — вторая запись: bd init в текущей папке; вывод stdout и stderr.
	Init(ctx context.Context) (string, error)
	// SetConfig — третья запись: bd config set key value (последовательные ID после init,
	// экран настроек).
	SetConfig(ctx context.Context, key, value string) error
	// ConfigUnset — четвёртая запись: bd config unset key (сброс настройки к умолчанию).
	ConfigUnset(ctx context.Context, key string) error
	// ConfigList — ключи базы: bd config list --json (чтение).
	ConfigList(ctx context.Context) (map[string]string, error)
	// ConfigGet — значение ключа и его location: bd config get key --json (чтение).
	ConfigGet(ctx context.Context, key string) (value, location string, err error)
	// Types — встроенные типы задач: bd types --json (чтение).
	Types(ctx context.Context) ([]bd.TypeInfo, error)
	// Memories — постоянная память bd: bd memories --json (чтение, вкладка Memory).
	Memories(ctx context.Context) ([]bd.Memory, error)
	// Formulas — формулы: bd formula list --json (чтение, вкладка Templates).
	Formulas(ctx context.Context) ([]bd.Formula, error)
	// Templates — шаблоны: bd list --include-templates (чтение, вкладка Templates).
	Templates(ctx context.Context) ([]bd.Issue, error)
	// AddLabel и RemoveLabel — пятая запись: bd label add|remove, свои группы (groups.go).
	AddLabel(ctx context.Context, ids []string, label string) error
	RemoveLabel(ctx context.Context, ids []string, label string) error
	// DoltStart — bd --readonly dolt start, когда сервер базы остановлен (dolt.go): не
	// запись, данные не меняются.
	DoltStart(ctx context.Context) (string, error)
}

// Options — зависимости и настройки модели; нулевые поля получают значения по умолчанию.
type Options struct {
	Source        Source
	InitialID     string
	PollEvery     time.Duration                              // 0 → 10s
	After         func(d time.Duration, msg tea.Msg) tea.Cmd // nil → tea.Tick
	Copy          func(string) error                         // nil → clip.Copy
	MarkdownStyle string                                     // "" → "dark"; "auto" не годится, см. main.markdownStyle
	Now           func() time.Time                           // nil → time.Now
	ListTimeout   time.Duration                              // 0 → 30s: предел на bd list
	DetailTimeout time.Duration                              // 0 → 15s: предел на bd show, bd comments, bd comments add, чтение настроек, вкладок Memory и Templates и bd config set/unset
	Lang          i18n.Lang                                  // язык интерфейса; нулевое значение — английский
	Project       string                                     // имя проекта в верхней строке; "" — только сводка
	// InitAllowed — можно предлагать bd init: --db, BEADS_DIR и BEADS_DB не заданы (решает main).
	InitAllowed bool
	InitDir     string        // абсолютный путь текущей папки: где bd init создаст базу
	InitTimeout time.Duration // 0 → 120s: предел на bd init
	// StartNoDB — main не нашёл .beads: старт сразу на экране без базы, без первого bd list.
	StartNoDB bool
	// Agents — сессии Claude Code для клавиш a и A; nil — claude не найден.
	Agents Agents
	// Exec отдаёт терминал внешней программе (claude attach); nil → tea.ExecProcess.
	Exec func(*exec.Cmd, tea.ExecCallback) tea.Cmd
	// Home — домашняя папка: пути в окне агента сокращаются до ~; "" — не сокращать.
	Home string
	// ProjectDir — корень проекта (папка с .beads): там запускаются новые сессии;
	// "" — InitDir.
	ProjectDir string
	// Term — куда писать сырые последовательности терминала, которых нет в командах
	// Bubble Tea v1 (alternate scroll, DECSET 1007); nil → os.Stdout.
	Term io.Writer
	// View — сохранённый вид проекта (фильтры и вкладка, viewstate.go); nil — по умолчанию.
	View *view.State
	// SaveView получает вид при каждом его изменении; nil — вид не сохраняется.
	SaveView func(view.State) error
	// Keys — свои клавиши действий (раздел "keys" config.json, keymap.Load); nil — умолчания.
	Keys map[string]string
	// SaveKeys записывает свои клавиши со страницы «Клавиши» настроек; nil — не сохраняются.
	SaveKeys func(map[string]string) error
	// Prefs — настройки интерфейса (раздел "ui" config.json): язык, где карточка.
	Prefs prefs.Prefs
	// SavePrefs записывает их со страницы «bdv» настроек; nil — не сохраняются.
	SavePrefs func(prefs.Prefs) error
	// AutoLang — язык «по системе» для выбора языка в настройках; нулевое — английский.
	AutoLang i18n.Lang
	// LangLocked — задан BDV_LANG: язык интерфейса — из него, настройка языка в этом
	// запуске только сохраняется.
	LangLocked bool
	// KeysErr — раздел "keys" не прочитался: клавиши по умолчанию, SaveKeys main не
	// задаёт, чтобы не затереть раздел, пока человек его не исправит.
	KeysErr error
}

// Сообщения модели.
type (
	listMsg struct {
		issues []bd.Issue
		sum    uint64 // контрольная сумма ответа bd list (listSummer); 0 — нет
		same   bool   // ответ тот же, что в прошлый раз: issues пустые, применять нечего
		err    error
		at     time.Time // когда запрошен: очередь сверяет с ним, что список свежий
	}
	// gen — поколение кеша задачи на момент запроса; см. Model.gen.
	showMsg struct {
		id  string
		gen int
		d   bd.Detail
		err error
	}
	commentsMsg struct {
		id  string
		gen int
		c   []bd.Comment
		err error
	}
	// addCommentMsg — ответ bd comments add для задачи id.
	addCommentMsg struct {
		id  string
		err error
	}
	// initMsg — ответ bd init: вывод stdout и stderr вместе; cfgErr — ошибка
	// bd config set issue_id_mode counter после успешного init (если выбраны
	// последовательные ID).
	initMsg struct {
		out    string
		err    error
		cfgErr error
	}
	pollMsg       struct{}
	toastClearMsg struct{ seq int }
)

// toastFor — сколько держится тост; copiedFor — окошко удачного копирования клавишами
// y Y D M C и напоминание «команда в буфере» после фоновой сессии (у копирования из
// окна агента и вкладки «Сессии» — agentToastFor: там ещё и куда вставить).
const (
	toastFor  = 2 * time.Second
	copiedFor = 3 * time.Second
)

const (
	focusTree   = "tree"
	focusDetail = "detail"
)

// rendered — кешированный рендер карточки.
type rendered struct {
	text  string
	links []string
}

// Model — состояние приложения.
type Model struct {
	o Options
	t *i18n.Catalog // тексты интерфейса языка o.Lang с текущими клавишами (keys.Render)
	// keys — клавиши действий главного экрана (keymap.go).
	keys keymap.Map

	// Корневой контекст всех вызовов bd; отменяется при выходе, чтобы идущие
	// процессы bd убивались, а не оставались сиротами.
	ctx    context.Context
	cancel context.CancelFunc
	// detailCtx — контекст bd show и bd comments выбранной задачи: при смене выбора
	// отменяется, и запросы задачи, мимо которой прошли (зажатая j), не копятся.
	detailCtx    context.Context
	detailCancel context.CancelFunc
	// listSum — контрольная сумма последнего применённого ответа bd list.
	listSum uint64

	width, height int

	// Загрузка списка.
	inFlight bool
	// reloadAgain — после ответа идущего list запустить ещё один: он был выдан
	// до записи и может не видеть её (reloadFresh).
	reloadAgain bool
	loadErr     error // ошибка первой загрузки, пока данных нет
	lastOK      time.Time
	// Первая строка ошибки фонового обновления при имеющихся данных.
	// Живёт до следующего успешного списка; смена выбора её не снимает.
	refreshErr string
	// dolt — сервер базы остановлен: автозапуск и причина из лога (dolt.go).
	dolt doltState

	// Тост — короткое сообщение в строке статуса; снимается toastClearMsg с тем же seq.
	// toastCopied — это удачное копирование: оно не в строке статуса, а в зелёном окошке
	// справа вверху (copiedBox).
	toast       string
	toastSeq    int
	toastCopied bool

	// Дерево.
	forest   *tree.Forest
	prefix   string // общий префикс ID (tree.ShortPrefix), в строках дерева не показывается
	opts     tree.Options
	exp      tree.Expansion
	rows     []tree.Row
	cursor   int
	offset   int
	selected string // ID задачи или tree.GroupKey заголовка группы
	focus    string
	status   string // сообщение в статус-строке

	// Кеш подробностей по ID задачи.
	details         map[string]bd.Detail
	showNotice      map[string]string
	showPending     map[string]bool
	comments        map[string][]bd.Comment
	commentsNotice  map[string]string
	commentsPending map[string]bool
	renders         map[string]rendered
	// gen — поколение кеша задачи: растёт при каждой инвалидации. Ответ show/comments,
	// выданный в старом поколении, отбрасывается, чтобы данные до изменения не легли в кеш.
	gen map[string]int

	vp    viewport.Model
	links []string // ссылки текущей карточки: links[n-1] — цель клавиши n

	// Поиск: строка ввода в статус-строке; сам запрос живёт в opts.Query.
	input  textinput.Model
	typing bool // режим ввода: руны идут в запрос, а не в команды
	// Выбор на момент начала поиска; Esc возвращает его после поиска без совпадений.
	preSearch string

	// mouseOff — перехват мыши выключен клавишей S: терминал сам выделяет текст.
	mouseOff bool
	// altScrollOff — S выключил и alternate scroll (1007): вернуть при S или выходе.
	altScrollOff bool

	help    bool // экран справки поверх всего
	helpOff int  // прокрутка справки, если она не влезает

	// Поле комментария внизу экрана; пока оно открыто, клавиши идут в него.
	commenting bool
	commentID  string         // задача, к которой пишется комментарий
	ta         textarea.Model // текст комментария
	sending    bool           // идёт bd comments add: поле заблокировано
	commentErr string         // очищенная первая строка ошибки отправки
	// commentTimeout — ошибка отправки — таймаут: комментарий мог сохраниться.
	commentTimeout bool
	drafts         map[string]string
	// forceComments — задачи, чьи комментарии запрашиваются один раз, даже если
	// в списке comment_count ещё 0: только что добавлен комментарий.
	forceComments map[string]bool

	// bd init в проекте без базы (init.go).
	noDB        bool     // экран ошибки первой загрузки — вариант «нет базы» с клавишей i
	initConfirm bool     // подтверждение: только y запускает bd init
	initRunning bool     // идёт bd init: работает только Ctrl+C
	initFail    []string // очищенный вывод неудачного bd init
	initFailMsg string   // причина неудачи: код выхода или таймаут; "" — неудачи не было
	initDone    bool     // bd init успешен, идёт первая загрузка
	initOut     []string // последние строки вывода успешного bd init
	initSeq     bool     // в подтверждении выбраны последовательные ID (c); иначе хеш bd
	initCfgErr  string   // ошибка bd config set после успешного init: видна до первой загрузки и в статусе

	// Экран настроек bd (settings.go).
	set settingsState

	// Окно отправки задачи в сессию Claude Code (agent.go).
	ag   agentState
	last *lastLaunch         // последняя запущенная фоновая сессия: o открывает её
	live map[string]liveList // списки сессий по аккаунтам для строки Session карточки
	// helpCtx — экран, с которого открыта справка (openHelp).
	helpCtx string
	// hideCard — карточка скрыта (z): дерево на весь экран, как в узком режиме.
	hideCard bool

	// Вкладки (tabs.go). Поля дерева выше (rows, cursor, offset, selected, opts.Query,
	// preSearch) принадлежат активной вкладке; состояние остальных лежит в views.
	tab       tab
	views     [tabCount]tabView
	mem       lazyTab // вкладка Memory
	templates lazyTab // вкладка Templates (формулы и шаблоны)
	sessT     lazyTab // вкладка «Сессии»: строки — ключи sess
	// sess — строки вкладки «Сессии» по ключу; sessConfirm — ключ сессии, остановку
	// которой ждёт y после x.
	sess        map[string]sessItem
	sessConfirm string

	// Свои группы (groups.go): отмеченные v задачи и строка ввода имени группы t/T.
	marked map[string]bool
	gp     groupPrompt

	// statusWin — окно статусов f (statuswin.go).
	statusWin statusWin

	// customStatuses — свои статусы проекта из status.custom для окна f (statuswin.go);
	// customSeq — номер последнего их запроса.
	customStatuses []string
	customSeq      int
	// wheeled — список пролистан колесом мыши: scrollTree не возвращает его к выбору,
	// пока не нажата клавиша (handleKey).
	wheeled bool
	// clicked — строка списка (Row.Key), по которой только что кликнули: второй клик по
	// ней — как Enter (treeClick). Клавиша и колесо его сбрасывают.
	clicked string
	// blocked — окно «Сначала — обязательные задачи» (blocked.go).
	blocked blockedWin

	// savedView — вид, отданный в Options.SaveView последним (viewstate.go).
	savedView view.State

	// Очередь (queue.go): её движок и окно.
	qe queue.Engine
	qw queueWin
	// listAt — когда запрошен последний применённый список задач.
	listAt time.Time
}

// New создаёт модель; первая загрузка стартует в Init.
func New(o Options) Model {
	if o.PollEvery == 0 {
		o.PollEvery = 10 * time.Second
	}
	if o.After == nil {
		o.After = func(d time.Duration, msg tea.Msg) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return msg })
		}
	}
	if o.Copy == nil {
		o.Copy = clip.Copy
	}
	if o.Exec == nil {
		o.Exec = tea.ExecProcess
	}
	if o.Term == nil {
		o.Term = os.Stdout
	}
	if o.MarkdownStyle == "" {
		// Запасной стиль без опроса терминала: "auto" спрашивал бы фон изнутри Update.
		o.MarkdownStyle = "dark"
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.ListTimeout == 0 {
		o.ListTimeout = 30 * time.Second
	}
	if o.DetailTimeout == 0 {
		o.DetailTimeout = 15 * time.Second
	}
	if o.InitTimeout == 0 {
		o.InitTimeout = 120 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	in := textinput.New()
	in.Prompt = "/"
	in.CharLimit = 200
	// Без мигания: курсор не порождает таймеров.
	in.Cursor.SetMode(cursor.CursorStatic)
	m := Model{
		o:               o,
		t:               i18n.For(o.Lang),
		ctx:             ctx,
		cancel:          cancel,
		inFlight:        !o.StartNoDB, // Init сразу запускает List, кроме старта без базы
		noDB:            o.StartNoDB,
		opts:            tree.Options{GroupByPriority: true},
		exp:             tree.Expansion{},
		focus:           focusTree,
		qe:              queue.New(os.Getpid(), agent.Alive),
		details:         map[string]bd.Detail{},
		showNotice:      map[string]string{},
		showPending:     map[string]bool{},
		comments:        map[string][]bd.Comment{},
		commentsNotice:  map[string]string{},
		commentsPending: map[string]bool{},
		renders:         map[string]rendered{},
		gen:             map[string]int{},
		vp:              viewport.New(0, 0),
		input:           in,
		ta:              newTextarea(),
		drafts:          map[string]string{},
		forceComments:   map[string]bool{},
		marked:          map[string]bool{},
	}
	// Тема — общая для программы палитра: каждая модель ставит свою (из настроек).
	setTheme(theme.Lookup(o.Prefs.Theme))
	var bad []string
	m.keys, bad = keymap.New(o.Keys)
	m.t = m.t.With(m.keys.Render)
	switch {
	case o.KeysErr != nil:
		m.status = m.t.KeysBroken(card.CleanLine(firstLine(o.KeysErr)))
	case len(bad) > 0:
		m.status = m.t.KeysSkipped(strings.Join(bad, ", "))
	}
	if o.View != nil {
		m.applyView(*o.View)
	}
	if o.InitialID != "" {
		// bdv <id> — посмотреть задачу: её показ (reveal) и клавиши этого запуска не
		// меняют сохранённый вид.
		m.o.SaveView = nil
	}
	// Вид на старте — уже сохранённый: пишется только изменение.
	m.savedView = m.viewState()
	return m
}

// Init запускает первую загрузку и таймер опроса. При StartNoDB (main не нашёл .beads)
// первой загрузки нет: сразу экран без базы.
func (m Model) Init() tea.Cmd {
	poll := m.o.After(m.o.PollEvery, pollMsg{})
	if m.o.StartNoDB {
		return poll
	}
	return tea.Batch(m.listCmd(), poll)
}

// Update маршрутизирует сообщения.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	m.persistView()
	return m, cmd
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		m.settingsScroll()
		if m.overlay() == ovAgent {
			// Список окна агента стал ниже — выбранная строка остаётся видна.
			if m.ag.conf.open {
				m.agentSettingsScroll()
			} else {
				m.agentScroll()
			}
		}
		return nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	case tea.MouseMsg:
		return m.handleMouse(msg)
	case listMsg:
		return m.onList(msg)
	case showMsg:
		return m.onShow(msg)
	case commentsMsg:
		return m.onComments(msg)
	case addCommentMsg:
		return m.onAddComment(msg)
	case groupDoneMsg:
		return m.onGroupDone(msg)
	case queueLaunchedMsg:
		return m.onQueueLaunched(msg)
	case queueLiveMsg:
		return m.onQueueLive(msg)
	case agentListMsg:
		return m.onAgentList(msg)
	case agentSentMsg:
		return m.onAgentSent(msg)
	case agentLaunchedMsg:
		return m.onAgentLaunched(msg)
	case agentOpenedMsg:
		return m.onAgentOpened(msg)
	case agentLiveMsg:
		return m.onAgentLive(msg)
	case initMsg:
		return m.onInit(msg)
	case doltStartMsg:
		return m.onDoltStart(msg)
	case doltRetryMsg:
		return m.onDoltRetry()
	case settingsMsg:
		return m.onSettings(msg)
	case settingSavedMsg:
		return m.onSettingSaved(msg)
	case sessionsMsg:
		return m.onSessions(msg)
	case sessStoppedMsg:
		return m.onSessStopped(msg)
	case memoriesMsg:
		return m.onMemories(msg)
	case templatesMsg:
		return m.onTemplates(msg)
	case customStatusesMsg:
		return m.onCustomStatuses(msg)
	case pollMsg:
		// Опрос не накладывается на идущую загрузку, но таймер планируется всегда.
		// Без базы опроса нет: он только повторял бы ту же ошибку.
		next := m.o.After(m.o.PollEvery, pollMsg{})
		if m.noDBIdle() {
			return next
		}
		return tea.Batch(m.reload(), next, m.queuePoll())
	case toastClearMsg:
		// Устаревший таймер не снимает более новое подтверждение.
		if msg.seq == m.toastSeq {
			m.toast, m.toastCopied = "", false
		}
		return nil
	}
	return nil
}

// --- Наблюдаемое состояние ---

// SelectedID — ID выбранной задачи, "#P<n>" для заголовка группы или "".
func (m Model) SelectedID() string { return m.selected }

// VisibleIDs — ID видимых строк левой панели активной вкладки по порядку; заголовки
// групп — "#P<n>", записи Memory — "memory:<ключ>", Templates — "formula:<имя>"
// и "template:<ID>".
func (m Model) VisibleIDs() []string {
	ids := make([]string, len(m.rows))
	for i, r := range m.rows {
		ids[i] = r.Key()
	}
	return ids
}

// Focus — активная панель: "tree" или "detail".
func (m Model) Focus() string { return m.focus }

// AltScrollOff — S выключил alternate scroll терминала (DECSET 1007) и не включил обратно:
// main возвращает режим после выхода из Bubble Tea (AltScrollOn).
func (m Model) AltScrollOff() bool { return m.altScrollOff }

// --- Загрузка ---

// listSummer — источник, который отдаёт и контрольную сумму ответа bd list
// (bd.Client.ListSum): тот же ответ не разбирается и не перестраивает дерево.
type listSummer interface {
	ListSum(ctx context.Context, prev uint64) ([]bd.Issue, uint64, bool, error)
}

func (m Model) listCmd() tea.Cmd {
	src, root, d, t := m.o.Source, m.ctx, m.o.ListTimeout, m.t
	prev := m.listSum
	if m.forest == nil {
		prev = 0 // применять нечего: нужен разобранный список
	}
	at := m.o.Now()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(root, d)
		defer cancel()
		if ls, ok := src.(listSummer); ok {
			issues, sum, same, err := ls.ListSum(ctx, prev)
			return listMsg{issues: issues, sum: sum, same: same, err: timeoutErr(ctx, err, d, t), at: at}
		}
		issues, err := src.List(ctx)
		return listMsg{issues: issues, err: timeoutErr(ctx, err, d, t), at: at}
	}
}

// quit отменяет корневой контекст и завершает программу.
func (m *Model) quit() tea.Cmd {
	m.cancel()
	return tea.Quit
}

// Close отменяет корневой контекст: идущие вызовы bd убиваются. main вызывает его
// всегда после выхода из Bubble Tea — и тогда, когда программа завершилась по сигналу
// (SIGINT/SIGTERM) и quit не вызывался. Повторный вызов безопасен.
func (m Model) Close() { m.cancel() }

// timeoutError — bd не уложился в отведённое время; текст — из каталога t.
type timeoutError struct {
	after time.Duration
	t     *i18n.Catalog
}

func (e timeoutError) Error() string { return e.t.TimedOut(e.after.Seconds()) }

// timeoutErr заменяет ошибку вызова, оборванного таймаутом ctx, на timeoutError;
// прочие ошибки возвращает как есть.
func timeoutErr(ctx context.Context, err error, d time.Duration, t *i18n.Catalog) error {
	if err != nil && (errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded)) {
		return timeoutError{after: d, t: t}
	}
	return err
}

// reload запускает List, если предыдущий запрос не в полёте.
func (m *Model) reload() tea.Cmd {
	if m.inFlight {
		return nil
	}
	m.inFlight = true
	return m.listCmd()
}

// reloadFresh — reload после записи: если list уже в полёте, он выдан до записи,
// поэтому после его ответа запускается ещё один (один раз, сколько бы записей ни было).
func (m *Model) reloadFresh() tea.Cmd {
	if m.inFlight {
		m.reloadAgain = true
		return nil
	}
	return m.reload()
}

// onList применяет ответ list и при отложенном reloadFresh запускает следующий.
func (m *Model) onList(msg listMsg) tea.Cmd {
	m.inFlight = false
	cmd := m.applyList(msg)
	if m.reloadAgain {
		m.reloadAgain = false
		return tea.Batch(cmd, m.reload())
	}
	return cmd
}

func (m *Model) applyList(msg listMsg) tea.Cmd {
	if msg.err != nil {
		cmd := m.noteListError(msg.err)
		if m.forest == nil {
			m.loadErr = msg.err
			// «no beads database found» при разрешённом bd init — экран без базы.
			m.noDB = m.o.InitAllowed && isNoDB(msg.err)
			m.initDone, m.initOut = false, nil
		} else {
			// Данные остаются прежними; первая строка stderr идёт в статус-строку очищенной.
			m.refreshErr = card.CleanLine(firstLine(msg.err))
		}
		return cmd
	}
	m.dolt = doltState{}
	if msg.same && m.forest != nil {
		// Список тот же байт в байт: ни дерево, ни карточки не меняются.
		m.loadErr, m.refreshErr = nil, ""
		m.lastOK = m.o.Now()
		m.listAt = msg.at
		return m.queueStep()
	}
	m.listSum = msg.sum
	var startTab tea.Cmd
	// Порядок важен: раскрытие замораживается по старому лесу и старым строкам,
	// пока они ещё не заменены новыми.
	old := m.forest
	if old != nil {
		rows := m.rows
		if m.tab != tabTasks {
			// Замораживаются строки дерева Tasks, а не строки активной вкладки.
			rows = tree.Rows(old, m.tasksOpts(), m.exp)
		}
		m.freezeExpansion(old, rows)
	}
	m.forest = tree.Build(msg.issues)
	// Лес на момент ухода нужен вкладке, только пока её выбор пропал: по нему ищется
	// замена. Выбор на месте — старый лес не держим (на 3000 задачах это ~10 МБ на вкладку).
	for t, v := range m.views {
		if v.forest == nil || tab(t) == m.tab {
			continue
		}
		if _, ok := m.forest.Issue(v.selected); ok || v.selected == "" {
			m.views[t].forest = nil
		}
	}
	// Префикс считается по всем задачам списка, а не только по видимым: иначе
	// он менялся бы от фильтров.
	m.prefix = tree.ShortPrefix(msg.issues)
	m.loadErr, m.refreshErr = nil, ""
	m.listAt = msg.at
	if m.initCfgErr != "" {
		// Ошибка bd config set: база создана, дерево открывается, предупреждение — в статусе.
		m.status = errorSt.Render("⚠ " + m.initCfgErr)
	}
	m.noDB, m.initDone, m.initOut, m.initFail, m.initFailMsg = false, false, nil, nil, ""
	m.initCfgErr = ""
	m.lastOK = m.o.Now()
	// Детей и заголовки связей карточка берёт из списка — старые рендеры неактуальны.
	clear(m.renders)

	if old == nil {
		if m.set.keys.noDB {
			// Страница клавиш была открыта с экрана без базы: база появилась — назад к дереву.
			m.closeSettings()
		}
		m.selected = m.applyInitialID()
		m.loadQueue()
		old = m.forest
		startTab = m.firstTabLoads()
	} else {
		m.dropStale(old)
	}
	m.pruneMarks()
	// Expansion, запрос и переключатели живут в m.exp и m.opts и не меняются.
	m.computeRows()
	// Замену исчезнувшей задаче ищем по старому лесу: в новом её может не быть.
	// force: рендеры сброшены, карточку перерисовываем, даже если выбор не сменился;
	// selectIndex же дозапросит подробности, выброшенные из кеша.
	return tea.Batch(m.selectIndex(m.targetIndex(old), true), m.queueStep(), startTab)
}

// freezeExpansion закрепляет в m.exp видимые ветки (Row.HasChildren в строках rows
// старого леса old), которые раскрыты по умолчанию и не имеют ручного значения: обновление
// не сворачивает их под пользователем, даже если открытых потомков не осталось (story 44).
// Свёрнутые по умолчанию ветки, узлы-листья и новые узлы не замораживаются и следуют
// общим правилам, чтобы новые задачи появлялись в дереве (story 46). Row.Expanded
// не годится: при поиске предки раскрыты принудительно.
// Группы не замораживаются: без ручного значения группа раскрыта всегда
// (tree.Expansion.GroupExpanded), а ручное сворачивание и так лежит в m.exp.
func (m *Model) freezeExpansion(old *tree.Forest, rows []tree.Row) {
	for _, r := range rows {
		if r.IsGroup {
			continue
		}
		id := r.Issue.ID
		if _, ok := m.exp[id]; r.HasChildren && !ok && old.DefaultExpanded(id) {
			m.exp[id] = true
		}
	}
}

// dropStale инвалидирует кеш задач, у которых изменился updated_at или которые исчезли
// из списка: выбрасывает подробности, комментарии, пометки об ошибках и флаги идущих
// запросов и поднимает поколение, чтобы ответы на уже идущие запросы отбросились.
// Без флага ensureDetail выдаст новый запрос. Кеш неизменившейся задачи, в том числе
// пометка об ошибке, остаётся: запрос не повторяется.
func (m *Model) dropStale(old *tree.Forest) {
	ids := map[string]bool{}
	addKeys(ids, m.details)
	addKeys(ids, m.showNotice)
	addKeys(ids, m.showPending)
	addKeys(ids, m.comments)
	addKeys(ids, m.commentsNotice)
	addKeys(ids, m.commentsPending)
	for id := range ids {
		if n, ok := m.forest.Issue(id); ok {
			if o, ok := old.Issue(id); ok && o.UpdatedAt.Equal(n.UpdatedAt) {
				continue
			}
		}
		m.gen[id]++
		delete(m.details, id)
		delete(m.showNotice, id)
		delete(m.showPending, id)
		delete(m.comments, id)
		delete(m.commentsNotice, id)
		delete(m.commentsPending, id)
	}
}

func addKeys[V any](set map[string]bool, mp map[string]V) {
	for id := range mp {
		set[id] = true
	}
}

// applyInitialID делает InitialID видимой. Возвращает ID для выбора или "", если задачи нет.
func (m *Model) applyInitialID() string {
	id := m.o.InitialID
	if id == "" || !m.reveal(id) {
		return ""
	}
	return id
}

// reveal показывает задачу id: раскрывает её предков и группу и закрепляет её
// (tree.Options.Pin) — она видна при любых фильтрах, а сами фильтры (c, e, R, окно
// статусов) и сохранённый вид не меняются. Если задачи нет в лесу, пишет об этом в
// статус и возвращает false.
func (m *Model) reveal(id string) bool {
	if _, ok := m.forest.Issue(id); !ok {
		m.status = m.t.NotFound(card.CleanLine(id))
		return false
	}
	m.expandTo(id)
	m.opts.Pin = id
	return true
}

// expandTo раскрывает предков id и его группу; фильтры не трогает.
func (m *Model) expandTo(id string) {
	for _, a := range tree.Ancestors(m.forest, id) {
		m.exp[a] = true
	}
	m.exp[tree.GroupKey(tree.GroupOf(m.forest, id))] = true
}

// --- Дерево и выбор ---

// rebuild пересчитывает видимые строки и ставит курсор на выбранную задачу.
// Если она скрылась, выбор переходит на ближайшую видимую (tree.Nearest), иначе на первую строку.
func (m *Model) rebuild() tea.Cmd {
	if m.forest == nil {
		return nil
	}
	m.computeRows()
	return m.selectIndex(m.targetIndex(m.forest), false)
}

// computeRows пересчитывает строки активной вкладки без смены выбора; после него
// обязателен selectIndex.
func (m *Model) computeRows() { m.rows = m.tabRows(m.tab) }

// targetIndex — строка выбранной задачи или замены для исчезнувшей; без выбора — первая задача.
// Задача, скрытая в свёрнутой группе, заменяется заголовком группы. Иначе замена ищется
// через tree.Nearest по лесу f среди видимых строк: сначала в той же группе, затем везде,
// затем заголовок её группы, иначе первая задача. Исчезнувший заголовок — см. groupFallback.
func (m Model) targetIndex(f *tree.Forest) int {
	if m.tab != tabTasks {
		// Плоские вкладки: без групп и веток.
		return m.flatTarget()
	}
	if i := m.indexOf(m.selected); i >= 0 {
		return i
	}
	if m.selected == "" {
		return m.firstTask()
	}
	pos := make(map[string]int, len(m.rows))
	for i, r := range m.rows {
		pos[r.Key()] = i
	}
	if p, ok := tree.ParseGroupKey(m.selected); ok {
		return m.groupFallback(p)
	}
	visible := func(id string) bool {
		_, ok := pos[id]
		return ok
	}
	near := ""
	if m.opts.GroupByPriority {
		g := tree.GroupOf(f, m.selected)
		if i, ok := pos[tree.GroupKey(g)]; ok && !m.rows[i].Expanded {
			return i
		}
		near = tree.Nearest(f, m.selected, func(id string) bool {
			return visible(id) && tree.GroupOf(f, id) == g
		})
	}
	if near == "" {
		near = tree.Nearest(f, m.selected, visible)
	}
	if i, ok := pos[near]; ok {
		return i
	}
	if m.opts.GroupByPriority {
		if i, ok := pos[tree.GroupKey(tree.GroupOf(f, m.selected))]; ok {
			return i
		}
	}
	return m.firstTask()
}

// groupFallback — замена выбранному заголовку группы p, которого нет среди строк:
// первый корень приоритета p (группировку выключили), иначе следующий заголовок,
// иначе предыдущий, иначе первая задача.
func (m Model) groupFallback(p int) int {
	for i, r := range m.rows {
		if !r.IsGroup && r.Issue.Priority == p && m.forest.ParentID(r.Issue.ID) == "" {
			return i
		}
	}
	prev := -1
	for i, r := range m.rows {
		if !r.IsGroup {
			continue
		}
		if r.Group > p {
			return i
		}
		prev = i
	}
	if prev >= 0 {
		return prev
	}
	return m.firstTask()
}

// firstTask — индекс первой строки-задачи; если задач нет, 0.
func (m Model) firstTask() int {
	for i, r := range m.rows {
		if !r.IsGroup {
			return i
		}
	}
	return 0
}

func (m Model) indexOf(id string) int {
	if id == "" {
		return -1
	}
	for i, r := range m.rows {
		if r.Key() == id {
			return i
		}
	}
	return -1
}

// selectIndex выбирает строку i; при смене задачи карточка прокручивается в начало.
// force перерисовывает карточку, даже если ID не изменился.
func (m *Model) selectIndex(i int, force bool) tea.Cmd {
	if len(m.rows) == 0 {
		changed := m.selected != ""
		if changed {
			m.status = "" // как и ниже: сообщение живёт до смены выбора
		}
		m.selected, m.cursor, m.offset = "", 0, 0
		if changed || force {
			m.refreshCard()
		}
		return nil
	}
	i = max(0, min(i, len(m.rows)-1))
	id := m.rows[i].Key()
	if m.opts.Pin != "" && id != m.opts.Pin {
		// Выбор уходит с закреплённой задачи (reveal): она снова под фильтрами. Строки
		// пересчитываются; если строки id больше нет (контекст закреплённой), выбор — на
		// ближайшую видимую, как при исчезновении задачи (targetIndex).
		m.opts.Pin = ""
		m.computeRows()
		if len(m.rows) == 0 {
			return m.selectIndex(0, force)
		}
		if i = m.indexOf(id); i < 0 {
			prev := m.selected
			m.selected = id
			i = m.targetIndex(m.forest)
			m.selected = prev
		}
		i = max(0, min(i, len(m.rows)-1))
		id = m.rows[i].Key()
	}
	changed := id != m.selected
	if changed && m.selected != "" {
		// Сообщение вроде «задача … не найдена» живёт до следующей смены выбора.
		m.status = ""
	}
	m.cursor, m.selected = i, id
	m.scrollTree()
	// Сводка группы зависит от фильтров и поиска, поэтому перерисовывается всегда; она дешёвая.
	if changed || force || m.rows[i].IsGroup {
		m.refreshCard()
	}
	if changed {
		m.vp.SetYOffset(0)
		// Вопрос «остановить?» был про прежнюю строку: y не должен остановить её.
		if m.sessConfirm != "" {
			m.sessConfirm, m.status = "", ""
		}
		if m.detailCancel != nil {
			m.detailCancel()
		}
		m.detailCtx, m.detailCancel = context.WithCancel(m.ctx)
		// Строка Session — при смене выбора, а не на каждом автообновлении:
		// claude agents тяжёлый (до 160 МБ), опрос раз в 10 с держал бы его постоянно.
		return tea.Batch(m.ensureDetail(), m.ensureSessionLive(id))
	}
	return m.ensureDetail()
}

// chromeRows — строки главного экрана вне тела панелей: верхняя строка, строка вкладок,
// пустая под ней (tabGap), две горизонтальные границы рамки и статус-строка.
func (m Model) chromeRows() int { return 4 + m.tabGap() }

// tabGap — пустая строка под вкладками: на экране от 24 строк, пока поле комментария
// не заняло всё тело.
func (m Model) tabGap() int {
	if m.height >= 24 && (!m.commenting || m.height-4-1-commentBoxH >= minPanelBody) {
		return 1
	}
	return 0
}

// bottom — карточка под списком (prefs.CardBottom): если окно не узкое и тела хватает
// на обе панели; иначе как обычно.
// Решает высота тела без поля комментария: открытое поле не перекидывает раскладку.
func (m Model) bottom() bool {
	return m.o.Prefs.Card == prefs.CardBottom && !m.narrow() && m.bodyRows() >= minBottomBody
}

// minBottomBody — меньше строк тела — карточка снизу не помещается рядом со списком.
const minBottomBody = 12

// treeRows и cardRows — высота тела списка и карточки (без рамок). Рядом — обе равны
// телу; карточка снизу — список две пятых, карточка остальное (за вычетом двух рамок).
// Если карточке снизу остаётся меньше minCardRows (открыто поле комментария), она
// прячется: список — на всё тело, cardRows — 0.
func (m Model) treeRows() int {
	h := m.treeHeight()
	if !m.bottom() {
		return h
	}
	if tr := max(3, (h-2)*2/5); h-2-tr >= minCardRows {
		return tr
	}
	return h
}

// cardRows — высота тела карточки (см. treeRows).
func (m Model) cardRows() int {
	if !m.bottom() {
		return m.treeHeight()
	}
	if tr := m.treeRows(); tr < m.treeHeight() {
		return m.treeHeight() - 2 - tr
	}
	return 0
}

// minCardRows — меньше строк тела карточка снизу не показывается.
const minCardRows = 3

// bodyRows — строки тела экрана: окно без chromeRows (поле комментария не вычтено).
func (m Model) bodyRows() int { return max(0, m.height-m.chromeRows()) }

// treeHeight — высота тела панелей: окно без chromeRows и открытого поля комментария.
// Если рядом с полем не остаётся minPanelBody строк, панели скрыты (0), а поле
// занимает всё тело. Списку и карточке достаётся по treeRows и cardRows.
func (m Model) treeHeight() int {
	h := m.bodyRows()
	if !m.commenting {
		return h
	}
	if h-commentBoxH >= minPanelBody {
		return h - commentBoxH
	}
	return 0
}

// scrollTree держит курсор в окне дерева.
func (m *Model) scrollTree() {
	h := m.treeRows()
	if m.wheeled && h > 0 {
		// Список пролистан колесом: до первой клавиши он остаётся, где его оставили.
		m.offset = max(0, min(m.offset, len(m.rows)-h))
		return
	}
	if h <= 0 {
		m.offset = 0
		return
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
	m.offset = max(0, min(m.offset, len(m.rows)-h))
}

// firstLine — первая строка ошибки bd или текст прочей ошибки.
func firstLine(err error) string {
	var be *bd.Error
	if errors.As(err, &be) {
		return be.FirstLine()
	}
	return err.Error()
}

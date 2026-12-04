// Пакет i18n — каталог строк интерфейса bdv и выбор языка по окружению.
// Новый язык — один файл с переменной *Catalog и строкой в For.
package i18n

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// Lang — язык интерфейса; нулевое значение — английский.
type Lang int

const (
	EN Lang = iota
	RU
)

// String — код языка: "en" или "ru".
func (l Lang) String() string {
	if l == RU {
		return "ru"
	}
	return "en"
}

// Detect выбирает язык: BDV_LANG, затем LC_ALL, LC_MESSAGES, LANG — первая непустая.
// Значение, начинающееся с "ru", даёт русский, любое другое — английский.
func Detect(getenv func(string) string) Lang {
	for _, k := range []string{"BDV_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(k); v != "" {
			if strings.HasPrefix(strings.ToLower(v), "ru") {
				return RU
			}
			return EN
		}
	}
	return EN
}

// For — каталог языка l; неизвестный язык даёт английский.
// Каталог общий для всех вызовов: менять его нельзя.
func For(l Lang) *Catalog {
	if l == RU {
		return ru
	}
	return en
}

// HelpKey — строка справки: клавиша и действие.
type HelpKey struct{ Key, Action string }

// HelpSection — секция справки.
type HelpSection struct {
	Title string
	Keys  []HelpKey
}

// Catalog — все тексты интерфейса одного языка. Постоянные тексты — поля; тексты
// с подстановкой хранятся форматными строками (поля …Fmt) и выдаются методами.
// Каждое поле обязано быть заполнено (TestCatalogsComplete).
type Catalog struct {
	// Экраны загрузки и ошибки первой загрузки.
	Loading   string
	TooSmall  string // окно меньше 20x6: единственная строка экрана
	LoadError string
	ErrorHint string

	// Сервер базы Dolt остановлен (app/dolt.go): bdv запускает bd dolt start.
	DoltDown           string // заголовок экрана вместо LoadError
	DoltWhy            string // почему bd не поднимает сервер сам
	DoltStoppedFmt     string // когда сервер остановился: время и путь к логу
	DoltLastErrorFmt   string // последняя ошибка лога: время и текст
	DoltStarting       string // идёт bd dolt start
	DoltWaiting        string // сервер запущен, bd ещё держит circuit breaker
	DoltNotSeen        string // ожидание кончилось: bd так и не увидел сервер
	DoltStartFailedFmt string // bd dolt start не помог: первая строка ошибки
	DoltStarted        string // тост: сервер запущен
	DoltHint           string // клавиши экрана
	DoltRetryHint      string // при дереве: r пробует починку снова

	// Проект без базы beads: предложение bd init, подтверждение, запуск.
	NoDB             string // заголовок экрана вместо LoadError
	InitHint         string // подсказка клавиш экрана без базы
	InitConfirmFmt   string // вопрос подтверждения: абсолютный путь текущей папки
	InitPrefixFmt    string // префикс по умолчанию bd: имя текущей папки
	InitConfirmHint  string // клавиши подтверждения
	InitIDsHash      string // режим ID по умолчанию bd (хеш)
	InitIDsSeq       string // последовательные ID (c в подтверждении)
	InitIDsFailedFmt string // ошибка bd config set issue_id_mode counter после init
	Initializing     string // идёт bd init
	InitFailedFmt    string // ошибка bd init: код выхода или таймаут
	ExitStatusFmt    string // код выхода bd в тексте ошибки bd init

	// Дерево.
	TasksFmt     string // шапка дерева: число строк
	EmptyTree    string
	NoIssues     string
	NoMatchesFmt string // поиск без совпадений: запрос
	NoReady      string // пустое дерево из-за фильтра «готовые» (R)
	WaitingFmt   string // счётчик заблокированных задач в верхней строке; знак ⊘ — снаружи
	NotFoundFmt  string // задача не найдена: id

	// Статус-строка.
	UpdatedFmt       string // время последнего обновления
	RefreshFailedFmt string // первая строка ошибки обновления
	FilterFmt        string // закреплённый запрос
	ClosedToggle     string // показаны закрытые
	HidingFmt        string // скрыты статусы (окно f): список через запятую
	NoShownStatuses  string // пустой список, а статусы скрыты окном f
	StatusTitle      string // заголовок окна статусов
	StatusKeys       string // строка клавиш окна статусов
	EventsToggle     string // показаны события
	NoGroupsToggle   string // группировка по приоритету выключена
	ReadyToggle      string // фильтр «готовые к работе» (R)
	CopiedFmt        string // y: скопирован ID
	CopiedCommandFmt string // команда агенту скопирована (C)
	KeysSkippedFmt   string // записи раздела keys config.json, которые bdv пропустил
	// Страница «bdv»: разделы и настройки интерфейса (prefs).
	SecInterface, SecKeys           string
	PrefLang, PrefCard, PrefTheme   string
	PrefWheel                       string
	LangAutoFmt                     string // «по системе (%s)»
	CardRightLabel, CardBottomLabel string
	WheelSelectLabel                string
	WheelScrollLabel                string
	// Приоритет (ui.priority, card.PrioText): название настройки, подписи видов, слова
	// P0–P4 полные (поле карточки, заголовок группы) и короткие (строки списков).
	PrefPriority                                     string
	PrioCodeWordLabel, PrioWordsLabel, PrioBarsLabel string
	PrioCodeLabel                                    string
	PrioNames, PrioShortNames                        [5]string
	PickHint                                         string // клавиши списка вариантов
	// Окно «Сначала — обязательные задачи» (a, A на задаче, которая ждёт других).
	BlockedTitle       string
	BlockedWaitsFmt    string // «%s «%s» ждёт других задач»: короткий id, заголовок
	BlockedStart       string // «Начать можно с:»
	BlockedInWork      string // пометка задачи в работе
	BlockedMissing     string // пометка задачи, которой нет в списке
	BlockedCycle       string // блокеры ждут друг друга по кругу
	BlockedKeysStart   string // клавиши на готовой задаче
	BlockedKeysOpen    string // на задаче в работе
	BlockedKeysGo      string // на прочих
	BlockedKeysClose   string // список пуст
	BlockedNoSession   string // o: сессии задачи нет или она закрыта
	LangLocked         string // BDV_LANG задан: он главнее настройки
	PrefsSaveFailedFmt string
	KeysHint           string            // клавиши страницы
	KeysHintNoDB       string            // клавиши страницы без базы: без Tab
	KeysCapture        string            // ждём новую клавишу
	KeysWhere          string            // где хранятся свои клавиши
	KeyTakenFmt        string            // клавиша %s занята действием %s
	KeyReservedFmt     string            // клавишу %s нельзя отдать действию
	KeyPinnedFmt       string            // клавиша %s — только для действия %s
	KeyDefaultFmt      string            // пометка изменённой: умолчание %s
	KeysSaveFailedFmt  string            // config.json не записан
	ConfigBusy         string            // config.json занят другим bdv (files.ErrLocked)
	KeysBrokenFmt      string            // раздел keys не прочитался
	KeysNoSaveBroken   string            // клавиши не сохраняются: раздел keys битый
	KeysNoSaveNoHome   string            // клавиши не сохраняются: некуда (нет домашней папки)
	KeyLabels          map[string]string // keymap.Action → название действия
	CopiedTitle        string            // Y: скопирован заголовок
	CopiedDesc         string            // D: скопировано описание
	CopiedCard         string            // M: скопирована карточка markdown
	NothingToCopy      string            // копировать нечего: пустое поле или заголовок группы
	CopyFailedFmt      string
	MouseOffToggle     string // перехват мыши выключен (S)
	SearchHint         string // подсказка клавиши поиска справа
	HelpHint           string // подсказка клавиши справки справа
	CommentHint        string // подсказка клавиши комментария справа

	// Вкладки (v1.4): строка вкладок, заголовки левой панели, пустые панели и ошибки.
	TabTasks           string
	TabSpecs           string
	TabDecisions       string
	TabMemory          string
	TabTemplates       string
	SpecsFmt           string // заголовок панели Specs: число строк
	DecisionsFmt       string // заголовок панели Decisions: число строк
	MemoryFmt          string // заголовок панели Memory: число записей
	TemplatesFmt       string // заголовок панели Templates: число формул и шаблонов
	TabLoading         string // идёт чтение вкладки Memory или Templates
	NoSpecs            string
	NoOpenSpecs        string // спеки есть, но все закрыты
	NoDecisions        string
	NoOpenDecisions    string // решения есть, но все закрыты
	NoMemories         string
	NoTemplates        string
	MemoryFailedFmt    string // ошибка bd memories: первая строка
	TemplatesFailedFmt string // ошибка bd formula list или bd list --include-templates
	KindFormula        string // пометка строки формулы
	KindTemplate       string // пометка строки шаблона
	TabsHint           string // подсказка клавиш вкладок справа в статус-строке
	ReloadHint         string // подсказка r во вкладках Memory и Templates

	// Поле комментария.
	CommentTitleFmt  string // заголовок рамки поля: id задачи
	CommentKeys      string // подсказка клавиш под полем
	CommentSending   string // идёт отправка
	CommentAdded     string // тост после успешной отправки
	CommentFailedFmt string // первая строка ошибки bd под полем
	// Таймаут отправки: текст таймаута и предупреждение, что bd мог успеть записать.
	CommentTimeoutFmt string

	// Отправка задачи в сессию Claude Code (клавиши a и A).
	AgentHint            string // подсказка клавиши a справа в статус-строке
	AgentTitle           string // заголовок окна
	AgentPlaceholders    string // подсказка справа от шаблона при правке
	AgentNewSession      string // строка «новая сессия»
	AgentMainAccount     string // имя основного аккаунта без имени из настроек
	AgentIdle            string
	AgentBusy            string
	AgentBackground      string
	AgentLoading         string // список ещё собирается
	AgentNoSessions      string // открытых сессий нет
	AgentKeys            string // клавиши окна
	AgentEditKeys        string // клавиши правки шаблона
	AgentNewHintFmt      string // что сделает Enter на «новая сессия»: папка
	AgentSessHint        string // Enter на сессии, куда вписать
	AgentEditHint        string // справа от команды: как её изменить
	AgentCopyHintFmt     string // Enter на сессии, куда не вписать: где она работает
	AgentTaskHere        string // в выбранную сессию эта задача уже отправлялась
	AgentCommandSection  string // секция команды окна
	AgentSessionsSection string // секция сессий окна
	AgentCommandsSection string // секция шаблонов в настройках
	AgentHerdrHint       string // Enter и o на сессии Herdr
	AgentBusyHint        string
	AgentBgHint          string
	AgentViaClipboard    string // колонка доставки: в терминал не вписать, только копия
	AgentViaOpen         string // колонка доставки фоновой: o открыть
	AgentSending         string
	AgentLaunching       string
	AgentSentFmt         string // команда, сессия, способ
	AgentCopiedFmt       string // команда, сессия
	AgentCopiedOnlyFmt   string // c на строке без сессии: команда
	AgentWhyDraft        string // почему скопировано: черновик
	AgentWhyNoPrompt     string // почему скопировано: поле ввода не видно
	// Настройки агента (s в окне).
	AgentSettingsTitle   string
	AgentSettingsFileFmt string // путь файла настроек
	AgentNameHint        string // подсказка при правке имени аккаунта
	AgentDefaultTemplate string
	AgentSpecTemplate    string // шаблон для эпиков (спек)
	AgentProgress        string // пункт настроек: правило прогресса новых сессий
	AgentProgressHint    string
	AgentOn, AgentOff    string
	// Вкладка «Сессии».
	TabSessions          string
	SessionsTitleFmt     string // заголовок панели: число сессий
	NoProjectSessions    string
	SessHint             string // клавиши вкладки в статус-строке
	SessStartedFmt       string // когда сессия запущена
	SessSentFmt          string // когда bdv отправил в закрытую сессию задачу
	SessKeyOpen          string
	SessKeyCopy          string
	SessKeyStop          string
	SessKeyForget        string
	SessDesktopStop      string
	SessConfirmStopFmt   string
	SessConfirmForgetFmt string
	SessStoppedFmt       string
	SessForgottenFmt     string
	SessCopiedFmt        string
	SessStopFailedFmt    string
	SessUnknownStop      string // где работает сессия, неизвестно: не останавливаем
	SessGoneFmt          string // сессии уже нет
	AgentSession         string // подпись строки сессии в карточке задачи
	AgentClosed          string // сессии из записи больше нет
	AgentAccounts        string
	AgentShown           string
	AgentHiddenState     string
	AgentTemplateHint    string
	AgentAccountHint     string
	AgentSettingsKeys    string
	AgentSaveKeys        string
	AgentNameTakenFmt    string // имя аккаунта уже у другого
	AgentSaved           string
	AgentLastAccount     string
	AgentUnsafe          string // команда с управляющими символами или ведущим «-»
	AgentNoEnterFmt      string // команда вписана, Enter не нажался: команда, сессия
	AgentNotConfirmedFmt string // Herdr не ответил: сессия
	AgentSendFailedFmt   string
	AgentLaunchedFmt     string // имя сессии, аккаунт
	AgentLaunchFailedFmt string
	AgentOpenFailedFmt   string
	AgentPastedHint      string // после attach фоновой: команда была в буфере
	AgentUnavailable     string // claude нет в PATH
	AgentPickTask        string // a без выбранной задачи
	AgentNotOpenable     string // o на сессии, которую отсюда не открыть (tmux, iTerm2, буфер)
	AgentConfigFailedFmt string // ошибка файла настроек bdv
	AgentSavedTemplate   string // шаблон сохранён по умолчанию

	// Ошибки bd.
	TimedOutFmt string // секунды строкой с DecimalSep
	DecimalSep  string

	// Карточка группы: заголовок «P1 · 3 tasks» и сводка по статусам.
	GroupTitleFmt string   // число и форма слова «задача»; P<n> — в заголовке рамки
	TaskForms     []string // формы слова «задача»: одна, несколько (2–4), много
	// plural выбирает индекс в TaskForms по числу; nil — английское правило.
	plural           func(n int) int
	StatusInProgress string
	StatusOpen       string
	StatusBlocked    string
	StatusDeferred   string
	StatusClosed     string

	// Бейджи статусов в карточке; неизвестный статус — в верхнем регистре как есть.
	BadgeOpen       string
	BadgeInProgress string
	BadgeBlocked    string
	BadgeDeferred   string
	BadgeClosed     string

	// Карточка.
	LinksFailedFmt    string
	CommentsFailedFmt string
	// Подписи полей шапки карточки.
	FieldStatus, FieldPriority, FieldType, FieldAssignee, FieldLabels string
	FieldProgress, FieldCreated, FieldUpdated, FieldClosed            string
	// Строка заблокированной задачи под полями карточки: число и форма «открытый блокер»; знак ⊘ — снаружи.
	WaitingOnFmt   string
	TicketWaitsFmt string // тикет спеки ждёт открытых блокеров: их id
	WaitsWithFmt   string // карточка: задача ждёт из-за предка %s (его блокеров)
	TicketReady    string // тикет спеки можно брать
	BlockerForms   []string

	// Экран настроек bd (v1.3, клавиша «,»).
	SettingsTitle string // заголовок рамки экрана настроек
	// Строка вкладок экрана настроек (settings_view.go): настройки bd проекта и bdv.
	SettingsTabProjectFmt string   // «bd · проект %s»
	SettingsTabNoProject  string   // вкладка bd, когда имя проекта неизвестно
	SettingsTabBdv        string   // «bdv · все проекты»
	SettingsTabSwitch     string   // справа от вкладок, пока Tab переключает
	SettingsLoading       string   // идёт чтение настроек
	SettingsLoadFailedFmt string   // ошибка чтения: первая строка ошибки bd
	SettingsLoadHint      string   // клавиши экрана ошибки чтения
	SettingsKeys          string   // клавиши экрана настроек
	SettingsSaving        string   // идёт bd config set/unset
	SettingsSections      []string // названия секций по порядку settings.Section
	SettingDefault        string   // пометка значения по умолчанию
	SettingFailedFmt      string   // ошибка записи под строкой: первая строка ошибки bd
	// Название, описание (под выбранной строкой) — по ключу bd; предупреждения — по Entry.Warn.
	SettingLabels map[string]string
	SettingDescs  map[string]string
	SettingWarns  map[string]string
	// Подтверждение изменения: «<key>: <старое> → <новое>».
	SettingConfirmFmt  string
	SettingConfirmKeys string
	InUseFmt           string   // удаление из списка: число, форма InUseForms, имя
	InUseForms         []string // «задача использует»: одна, несколько, много
	// Поле ввода числа.
	NumberPrompt  string
	NumberKeys    string
	NotInt        string
	NotNumber     string
	RangeFmt      string // от, до
	AtLeastFmt    string // от
	AboveOtherFmt string // ключ, его значение
	BelowOtherFmt string // ключ, его значение
	// Редактор списка.
	ListBuiltin   string
	ListCustom    string
	ListNone      string
	ListKeys      string
	ListAddPrompt string
	ListAddKeys   string
	BadName       string
	DuplicateFmt  string
	IsBuiltinFmt  string
	// Сброс сломал бы min_hash_length ≤ max_hash_length: ключ, значение, ключ, значение.
	UnsetBreaksFmt string
	// Упавшие bd config get: число, форма ReadFailedForms; r повторяет чтение.
	ReadFailedFmt   string
	ReadFailedForms []string
	// Подвал экрана: значения могут переопределяться окружением и глобальным конфигом.
	SettingsEnvNote string

	// Справка.
	HelpTitle     string
	HelpScroll    string
	HelpLeft      []HelpSection
	HelpRight     []HelpSection
	LegendWaiting string // слово к значку ⊘ в легенде справки
	HelpNote      string // строка во всю ширину под колонками: как выделять текст мышью

	// Командная строка: --help, аргументы, preflight.
	Usage string
	// bdv group — свои группы из командной строки (groupcmd.go).
	GroupUsage          string
	ListUsage           string // bdv list --help
	ListNoTasks         string // bdv list: под фильтры ничего не подошло
	ListConflict        string // --group вместе с --no-group
	ListBadStatusFmt    string // неизвестный статус
	ListNotEpicFmt      string // --epic не на эпике
	SkillUsage          string // bdv skill --help
	SkillInstalledFmt   string // скилл записан в путь
	SkillNoDirs         string // нет ни одной папки аккаунта Claude Code
	GroupAddedFmt       string // добавлено N задач в группу name
	GroupRemovedFmt     string
	GroupDeletedFmt     string // группа name распущена, N задач
	GroupNone           string
	GroupNotFoundFmt    string
	GroupNoReadyFmt     string
	GroupBadName        string
	GroupUnknownIDFmt   string
	GroupAmbiguousIDFmt string // короткий ID подходит к нескольким: id, кандидаты
	GroupUnknownCmdFmt  string
	// Группы в TUI (groups.go).
	GroupPickTask     string
	GroupNoGroups     string
	GroupAddPrompt    string // «В группу (%d) ▸»: число задач
	GroupRemovePrompt string
	GroupKind         string // чип карточки группы
	GroupCardHint     string
	MarkedFmt         string // отмечено N задач
	MarkHint          string // подсказки при отметках
	// Очередь (app/queue.go).
	QueueAccountLabel         string
	QueueCommandLabel         string
	QueueCurrentLabel         string
	QueueEditRunning          string
	QueueElsewhere            string
	QueueExplain              string
	QueueKeysPaused           string
	QueueKeysRunning          string
	QueueKeysStart            string
	QueueNothing              string
	QueueNowWord              string
	QueueOrderSection         string
	QueuePauseBdvClosed       string
	QueuePauseNoReady         string
	QueuePauseTargetGone      string
	QueuePauseUser            string
	QueueRunningWord          string
	QueueRunSection           string
	QueueStateLabel           string
	QueueStopConfirm          string
	QueueTitle                string
	QueueWaitsYou             string
	QueueWord                 string
	QueueStartRow             string
	QueueDoneFmt              string
	QueueLaunchedFmt          string
	QueueMoreFmt              string
	QueueNowFmt               string
	QueueOtherFmt             string
	QueuePauseLaunchFailedFmt string
	QueuePauseSessionEndedFmt string
	QueueStoppedFmt           string
	HelpKeys                  string // текст --help после строки использования
	ErrDBValue                string
	ErrFlagValueFmt           string // флагу нужно значение
	ErrUnknownFlagFmt         string
	ErrExtraArgFmt            string
	ErrNoBD                   string
	ErrNoBeadsFmt             string
}

// InitConfirm — вопрос перед bd init в папке dir.
func (c *Catalog) InitConfirm(dir string) string { return fmt.Sprintf(c.InitConfirmFmt, dir) }

// InitPrefix — префикс задач, который выберет bd init.
func (c *Catalog) InitPrefix(p string) string { return fmt.Sprintf(c.InitPrefixFmt, p) }

// InitIDsFailed — bd config set для последовательных ID завершился ошибкой msg.
func (c *Catalog) InitIDsFailed(msg string) string { return fmt.Sprintf(c.InitIDsFailedFmt, msg) }

// InitFailed — bd init завершился ошибкой msg.
func (c *Catalog) InitFailed(msg string) string { return fmt.Sprintf(c.InitFailedFmt, msg) }

// ExitStatus — код выхода bd code.
func (c *Catalog) ExitStatus(code int) string { return fmt.Sprintf(c.ExitStatusFmt, code) }

// Tasks — шапка дерева, n — число видимых строк.
func (c *Catalog) Tasks(n int) string { return fmt.Sprintf(c.TasksFmt, n) }

// SpecsTitle — заголовок панели Specs с n строками.
func (c *Catalog) SpecsTitle(n int) string { return fmt.Sprintf(c.SpecsFmt, n) }

// DecisionsTitle — заголовок панели Decisions с n строками.
func (c *Catalog) DecisionsTitle(n int) string { return fmt.Sprintf(c.DecisionsFmt, n) }

// MemoryTitle — заголовок панели Memory с n записями.
func (c *Catalog) MemoryTitle(n int) string { return fmt.Sprintf(c.MemoryFmt, n) }

// TemplatesTitle — заголовок панели Templates с n строками.
func (c *Catalog) TemplatesTitle(n int) string { return fmt.Sprintf(c.TemplatesFmt, n) }

// MemoryFailed — чтение памяти bd не удалось.
func (c *Catalog) MemoryFailed(msg string) string { return fmt.Sprintf(c.MemoryFailedFmt, msg) }

// TemplatesFailed — чтение формул или шаблонов не удалось.
func (c *Catalog) TemplatesFailed(msg string) string { return fmt.Sprintf(c.TemplatesFailedFmt, msg) }

// NoMatches — пустое дерево при поиске q.
func (c *Catalog) NoMatches(q string) string { return fmt.Sprintf(c.NoMatchesFmt, q) }

// NotFound — задачи id нет в списке.
func (c *Catalog) NotFound(id string) string { return fmt.Sprintf(c.NotFoundFmt, id) }

// BlockedWaits — заголовок окна «Сначала»: задача short «title» ждёт других задач.
func (c *Catalog) BlockedWaits(short, title string) string {
	return fmt.Sprintf(c.BlockedWaitsFmt, short, title)
}

// CopiedCommand — тост после C: команда агенту в буфере.
func (c *Catalog) CopiedCommand(cmd string) string { return fmt.Sprintf(c.CopiedCommandFmt, cmd) }

// KeysSkipped — какие свои клавиши из config.json пропущены.
func (c *Catalog) KeysSkipped(list string) string { return fmt.Sprintf(c.KeysSkippedFmt, list) }

// KeyTaken — отказ: клавиша key уже у действия by.
func (c *Catalog) KeyTaken(key, by string) string { return fmt.Sprintf(c.KeyTakenFmt, key, by) }

// KeyPinned — отказ: клавиша key закреплена за действием for.
func (c *Catalog) KeyPinned(key, forAction string) string {
	return fmt.Sprintf(c.KeyPinnedFmt, key, forAction, key)
}

// KeyReserved — отказ: клавиша key не отдаётся действию.
func (c *Catalog) KeyReserved(key string) string { return fmt.Sprintf(c.KeyReservedFmt, key) }

// KeyDefault — пометка изменённой клавиши: какая была по умолчанию.
func (c *Catalog) KeyDefault(key string) string { return fmt.Sprintf(c.KeyDefaultFmt, key) }

// KeysBroken — раздел keys config.json не прочитался.
func (c *Catalog) KeysBroken(msg string) string { return fmt.Sprintf(c.KeysBrokenFmt, msg) }

// LangAuto — вариант «по системе» с языком, который он сейчас даёт.
func (c *Catalog) LangAuto(lang string) string { return fmt.Sprintf(c.LangAutoFmt, lang) }

// PrefsSaveFailed — настройки интерфейса не записались в config.json.
func (c *Catalog) PrefsSaveFailed(msg string) string { return fmt.Sprintf(c.PrefsSaveFailedFmt, msg) }

// KeysSaveFailed — свои клавиши не записались в config.json.
func (c *Catalog) KeysSaveFailed(msg string) string { return fmt.Sprintf(c.KeysSaveFailedFmt, msg) }

// Updated — время t последнего успешного обновления.
func (c *Catalog) Updated(t string) string { return fmt.Sprintf(c.UpdatedFmt, t) }

// Hiding — скрытые статусы в статус-строке.
func (c *Catalog) Hiding(list string) string { return fmt.Sprintf(c.HidingFmt, list) }

// RefreshFailed — ошибка фонового обновления.
func (c *Catalog) RefreshFailed(msg string) string { return fmt.Sprintf(c.RefreshFailedFmt, msg) }

// Filter — закреплённый запрос поиска.
func (c *Catalog) Filter(q string) string { return fmt.Sprintf(c.FilterFmt, q) }

// Copied — подтверждение копирования id.
func (c *Catalog) Copied(id string) string { return fmt.Sprintf(c.CopiedFmt, id) }

// CopyFailed — ошибка копирования.
func (c *Catalog) CopyFailed(msg string) string { return fmt.Sprintf(c.CopyFailedFmt, msg) }

// CommentTitle — заголовок поля комментария к задаче id.
func (c *Catalog) CommentTitle(id string) string { return fmt.Sprintf(c.CommentTitleFmt, id) }

// CommentFailed — ошибка отправки комментария.
func (c *Catalog) CommentFailed(msg string) string { return fmt.Sprintf(c.CommentFailedFmt, msg) }

// CommentTimeout — таймаут отправки комментария msg: он мог сохраниться.
func (c *Catalog) CommentTimeout(msg string) string { return fmt.Sprintf(c.CommentTimeoutFmt, msg) }

// TimedOut — bd не ответил за sec секунд; дробная часть через DecimalSep.
func (c *Catalog) TimedOut(sec float64) string {
	s := strconv.FormatFloat(sec, 'f', -1, 64)
	return fmt.Sprintf(c.TimedOutFmt, strings.ReplaceAll(s, ".", c.DecimalSep))
}

// LinksFailed — ошибка bd show в карточке.
func (c *Catalog) LinksFailed(msg string) string { return fmt.Sprintf(c.LinksFailedFmt, msg) }

// CommentsFailed — ошибка bd comments в карточке.
func (c *Catalog) CommentsFailed(msg string) string { return fmt.Sprintf(c.CommentsFailedFmt, msg) }

// ProjectTab — вкладка настроек bd проекта p ("" — без имени).
func (c *Catalog) ProjectTab(p string) string {
	if p == "" {
		return c.SettingsTabNoProject
	}
	return fmt.Sprintf(c.SettingsTabProjectFmt, p)
}

// SettingsLoadFailed — чтение настроек не удалось.
func (c *Catalog) SettingsLoadFailed(msg string) string {
	return fmt.Sprintf(c.SettingsLoadFailedFmt, msg)
}

// SettingFailed — запись настройки не удалась.
func (c *Catalog) SettingFailed(msg string) string { return fmt.Sprintf(c.SettingFailedFmt, msg) }

// SettingConfirm — строка подтверждения изменения ключа key со старого значения на новое.
func (c *Catalog) SettingConfirm(key, old, new string) string {
	return fmt.Sprintf(c.SettingConfirmFmt, key, old, new)
}

// InUse — n задач текущего списка используют статус или тип name.
func (c *Catalog) InUse(n int, name string) string {
	return fmt.Sprintf(c.InUseFmt, n, c.form(n, c.InUseForms), name)
}

// Range — число должно быть от a до b.
func (c *Catalog) Range(a, b string) string { return fmt.Sprintf(c.RangeFmt, a, b) }

// AtLeast — число должно быть не меньше a.
func (c *Catalog) AtLeast(a string) string { return fmt.Sprintf(c.AtLeastFmt, a) }

// AboveOther — число больше значения v ключа key.
func (c *Catalog) AboveOther(key, v string) string { return fmt.Sprintf(c.AboveOtherFmt, key, v) }

// BelowOther — число меньше значения v ключа key.
func (c *Catalog) BelowOther(key, v string) string { return fmt.Sprintf(c.BelowOtherFmt, key, v) }

// UnsetBreaks — сброс сделал бы ключ a (=av) больше ключа b (=bv).
func (c *Catalog) UnsetBreaks(a, av, b, bv string) string {
	return fmt.Sprintf(c.UnsetBreaksFmt, a, av, b, bv)
}

// ReadFailed — n настроек не прочитались.
func (c *Catalog) ReadFailed(n int) string {
	return fmt.Sprintf(c.ReadFailedFmt, n, c.form(n, c.ReadFailedForms))
}

// Duplicate — name уже есть в списке.
func (c *Catalog) Duplicate(name string) string { return fmt.Sprintf(c.DuplicateFmt, name) }

// IsBuiltin — name встроен в bd.
func (c *Catalog) IsBuiltin(name string) string { return fmt.Sprintf(c.IsBuiltinFmt, name) }

// form — форма слова из forms (одна, несколько, много) для числа n по правилу языка.
func (c *Catalog) form(n int, forms []string) string {
	i := 0
	if c.plural != nil {
		i = c.plural(n)
	} else if n != 1 {
		i = 2
	}
	return forms[i]
}

// GroupTitle — первая строка карточки группы с n задачами.
func (c *Catalog) GroupTitle(n int) string {
	return fmt.Sprintf(c.GroupTitleFmt, n, c.form(n, c.TaskForms))
}

// Waiting — счётчик n заблокированных задач в верхней строке.
func (c *Catalog) Waiting(n int) string { return fmt.Sprintf(c.WaitingFmt, n) }

// TicketWaits — чего ждёт тикет спеки.
func (c *Catalog) TicketWaits(ids string) string { return fmt.Sprintf(c.TicketWaitsFmt, ids) }

// WaitsWith — строка карточки задачи, которая ждёт из-за предка id (его блокеров).
func (c *Catalog) WaitsWith(id string) string { return fmt.Sprintf(c.WaitsWithFmt, id) }

// WaitingOn — строка карточки задачи, которую держат n открытых блокеров.
func (c *Catalog) WaitingOn(n int) string {
	return fmt.Sprintf(c.WaitingOnFmt, n, c.form(n, c.BlockerForms))
}

// StatusLabel — название статуса для сводки; неизвестный статус — как есть.
func (c *Catalog) StatusLabel(status string) string {
	switch status {
	case "in_progress":
		return c.StatusInProgress
	case "open":
		return c.StatusOpen
	case "blocked":
		return c.StatusBlocked
	case "deferred":
		return c.StatusDeferred
	case "closed":
		return c.StatusClosed
	}
	return status
}

// Badge — текст бейджа статуса; неизвестный статус — в верхнем регистре.
func (c *Catalog) Badge(status string) string {
	switch status {
	case "open":
		return c.BadgeOpen
	case "in_progress":
		return c.BadgeInProgress
	case "blocked":
		return c.BadgeBlocked
	case "deferred":
		return c.BadgeDeferred
	case "closed":
		return c.BadgeClosed
	}
	return strings.ToUpper(status)
}

// pluralRU — русское правило: 1 задача, 2–4 задачи, 5–20 задач, 21 задача…
func pluralRU(n int) int {
	n %= 100
	switch {
	case n >= 11 && n <= 14:
		return 2
	case n%10 == 1:
		return 0
	case n%10 >= 2 && n%10 <= 4:
		return 1
	}
	return 2
}

// ErrFlagValue — у флага f нет значения.
func (c *Catalog) ErrFlagValue(f string) string { return fmt.Sprintf(c.ErrFlagValueFmt, f) }

// ErrUnknownFlag — неизвестный флаг командной строки.
func (c *Catalog) ErrUnknownFlag(f string) string { return fmt.Sprintf(c.ErrUnknownFlagFmt, f) }

// ErrExtraArg — второй позиционный аргумент.
func (c *Catalog) ErrExtraArg(a string) string { return fmt.Sprintf(c.ErrExtraArgFmt, a) }

// ErrNoBeads — каталог .beads не найден от dir вверх.
func (c *Catalog) ErrNoBeads(dir string) string { return fmt.Sprintf(c.ErrNoBeadsFmt, dir) }

// AgentNewHint — Enter на «новая сессия»: в какой папке запустится claude --bg.
func (c *Catalog) AgentNewHint(dir string) string { return fmt.Sprintf(c.AgentNewHintFmt, dir) }

// AgentSent — команда вписана в сессию.
func (c *Catalog) AgentSent(cmd, sess, via string) string {
	return fmt.Sprintf(c.AgentSentFmt, cmd, sess, via)
}

// AgentCopied — команда скопирована для сессии.
func (c *Catalog) AgentCopied(cmd, sess string) string {
	return fmt.Sprintf(c.AgentCopiedFmt, cmd, sess)
}

// SessionsTitle — заголовок панели вкладки «Сессии».
func (c *Catalog) SessionsTitle(n int) string { return fmt.Sprintf(c.SessionsTitleFmt, n) }

// SessStarted — когда сессия запущена.
func (c *Catalog) SessStarted(at string) string { return fmt.Sprintf(c.SessStartedFmt, at) }

// SessSent — когда bdv отправил задачу в закрытую сессию.
func (c *Catalog) SessSent(at string) string { return fmt.Sprintf(c.SessSentFmt, at) }

// SessConfirmStop — вопрос перед остановкой сессии.
func (c *Catalog) SessConfirmStop(name string) string { return fmt.Sprintf(c.SessConfirmStopFmt, name) }

// SessConfirmForget — вопрос перед тем, как забыть закрытую сессию.
func (c *Catalog) SessConfirmForget(name string) string {
	return fmt.Sprintf(c.SessConfirmForgetFmt, name)
}

// SessStopped — сессия остановлена.
func (c *Catalog) SessStopped(name string) string { return fmt.Sprintf(c.SessStoppedFmt, name) }

// SessForgotten — закрытая сессия забыта.
func (c *Catalog) SessForgotten(name string) string { return fmt.Sprintf(c.SessForgottenFmt, name) }

// SessCopied — команда открытия сессии скопирована.
func (c *Catalog) SessCopied(cmd string) string { return fmt.Sprintf(c.SessCopiedFmt, cmd) }

// SessGone — сессии уже нет.
func (c *Catalog) SessGone(name string) string { return fmt.Sprintf(c.SessGoneFmt, name) }

// SessStopFailed — сессия не остановилась.
func (c *Catalog) SessStopFailed(err string) string { return fmt.Sprintf(c.SessStopFailedFmt, err) }

// AgentCopyHint — Enter на сессии, куда не вписать (Claude Desktop, Ghostty…).
func (c *Catalog) AgentCopyHint(app string) string { return fmt.Sprintf(c.AgentCopyHintFmt, app) }

// AgentCopiedOnly — команда скопирована (c на строке «новая сессия»).
func (c *Catalog) AgentCopiedOnly(cmd string) string { return fmt.Sprintf(c.AgentCopiedOnlyFmt, cmd) }

// AgentNoEnter — команда вписана в сессию, но Enter не нажался.
func (c *Catalog) AgentNoEnter(cmd, sess string) string {
	return fmt.Sprintf(c.AgentNoEnterFmt, cmd, sess)
}

// AgentNotConfirmed — Herdr не подтвердил отправку в сессию.
func (c *Catalog) AgentNotConfirmed(sess string) string {
	return fmt.Sprintf(c.AgentNotConfirmedFmt, sess)
}

// AgentSendFailed — отправка не удалась.
func (c *Catalog) AgentSendFailed(msg string) string { return fmt.Sprintf(c.AgentSendFailedFmt, msg) }

// AgentLaunched — запущена фоновая сессия.
func (c *Catalog) AgentLaunched(name, acc string) string {
	return fmt.Sprintf(c.AgentLaunchedFmt, name, acc)
}

// AgentLaunchFailed — claude --bg не запустил сессию.
func (c *Catalog) AgentLaunchFailed(msg string) string {
	return fmt.Sprintf(c.AgentLaunchFailedFmt, msg)
}

// AgentOpenFailed — claude attach или hc attach не открыл сессию.
func (c *Catalog) AgentOpenFailed(msg string) string {
	return fmt.Sprintf(c.AgentOpenFailedFmt, msg)
}

// AgentConfigFailed — файл настроек bdv не прочитан или не записан.
func (c *Catalog) AgentConfigFailed(msg string) string {
	return fmt.Sprintf(c.AgentConfigFailedFmt, msg)
}

// AgentSettingsFile — куда сохраняются настройки агента.
func (c *Catalog) AgentSettingsFile(p string) string { return fmt.Sprintf(c.AgentSettingsFileFmt, p) }

// AgentNameTaken — имя уже у другого аккаунта.
func (c *Catalog) AgentNameTaken(name string) string { return fmt.Sprintf(c.AgentNameTakenFmt, name) }

// GroupAdded — итог bdv group add.
func (c *Catalog) GroupAdded(n int, name string) string { return fmt.Sprintf(c.GroupAddedFmt, n, name) }

// GroupRemoved — итог bdv group remove.
func (c *Catalog) GroupRemoved(n int, name string) string {
	return fmt.Sprintf(c.GroupRemovedFmt, n, name)
}

// GroupDeleted — итог bdv group delete.
func (c *Catalog) GroupDeleted(name string, n int) string {
	return fmt.Sprintf(c.GroupDeletedFmt, name, n)
}

// GroupNotFound — нет ни группы, ни эпика с таким именем.
func (c *Catalog) GroupNotFound(name string) string { return fmt.Sprintf(c.GroupNotFoundFmt, name) }

// ListBadStatus — у --status неизвестное значение s.
func (c *Catalog) ListBadStatus(s string) string { return fmt.Sprintf(c.ListBadStatusFmt, s) }

// ListNotEpic — --epic указывает на задачу id, которая не эпик.
func (c *Catalog) ListNotEpic(id string) string { return fmt.Sprintf(c.ListNotEpicFmt, id) }

// SkillInstalled — итог bdv skill install для одного файла.
func (c *Catalog) SkillInstalled(path string) string { return fmt.Sprintf(c.SkillInstalledFmt, path) }

// GroupNoReady — в группе нет задачи, которую можно брать.
func (c *Catalog) GroupNoReady(name string) string { return fmt.Sprintf(c.GroupNoReadyFmt, name) }

// GroupUnknownID — задачи нет.
func (c *Catalog) GroupUnknownID(id string) string { return fmt.Sprintf(c.GroupUnknownIDFmt, id) }

// GroupAmbiguousID — короткий ID подходит к нескольким задачам.
func (c *Catalog) GroupAmbiguousID(id, hits string) string {
	return fmt.Sprintf(c.GroupAmbiguousIDFmt, id, hits)
}

// GroupUnknownCmd — неизвестная подкоманда bdv group.
func (c *Catalog) GroupUnknownCmd(cmd string) string { return fmt.Sprintf(c.GroupUnknownCmdFmt, cmd) }

// Marked — сколько задач отмечено (v).
func (c *Catalog) Marked(n int) string { return fmt.Sprintf(c.MarkedFmt, n) }

// QueueDone — текст очереди QueueDoneFmt.
func (c *Catalog) QueueDone(target string, n int) string {
	return fmt.Sprintf(c.QueueDoneFmt, target, n)
}

// QueueLaunched — текст очереди QueueLaunchedFmt.
func (c *Catalog) QueueLaunched(id, name string) string {
	return fmt.Sprintf(c.QueueLaunchedFmt, id, name)
}

// QueueMore — текст очереди QueueMoreFmt.
func (c *Catalog) QueueMore(n int) string { return fmt.Sprintf(c.QueueMoreFmt, n) }

// QueueNow — текст очереди QueueNowFmt.
func (c *Catalog) QueueNow(id, name string) string { return fmt.Sprintf(c.QueueNowFmt, id, name) }

// QueueOther — текст очереди QueueOtherFmt.
func (c *Catalog) QueueOther(name string) string { return fmt.Sprintf(c.QueueOtherFmt, name) }

// QueuePauseLaunchFailed — текст очереди QueuePauseLaunchFailedFmt.
func (c *Catalog) QueuePauseLaunchFailed(err string) string {
	return fmt.Sprintf(c.QueuePauseLaunchFailedFmt, err)
}

// QueuePauseSessionEnded — текст очереди QueuePauseSessionEndedFmt.
func (c *Catalog) QueuePauseSessionEnded(name, id string) string {
	return fmt.Sprintf(c.QueuePauseSessionEndedFmt, name, id)
}

// QueueStopped — текст очереди QueueStoppedFmt.
func (c *Catalog) QueueStopped(target string) string { return fmt.Sprintf(c.QueueStoppedFmt, target) }

// With — копия каталога, где f применена ко всем строкам, в том числе в картах, срезах
// и вложенных структурах (разделы справки): так bdv подставляет в тексты текущие клавиши
// (метки {k:…}, internal/keymap). Исходный каталог общий для всех моделей и не меняется.
func (c *Catalog) With(f func(string) string) *Catalog {
	out := *c // неэкспортируемые поля копируются как есть
	setStrings(reflect.ValueOf(&out).Elem(), f)
	return &out
}

// setStrings применяет f к строкам экспортируемых полей структуры v (адресуемой).
func setStrings(v reflect.Value, f func(string) string) {
	for i := range v.NumField() {
		if fv := v.Field(i); fv.CanSet() {
			fv.Set(mapStrings(fv, f))
		}
	}
}

// mapStrings — копия v, где f применена ко всем строкам.
func mapStrings(v reflect.Value, f func(string) string) reflect.Value {
	switch v.Kind() {
	case reflect.String:
		return reflect.ValueOf(f(v.String())).Convert(v.Type())
	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		setStrings(out, f)
		return out
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			out.Index(i).Set(mapStrings(v.Index(i), f))
		}
		return out
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		for it := v.MapRange(); it.Next(); {
			out.SetMapIndex(it.Key(), mapStrings(it.Value(), f))
		}
		return out
	}
	return v
}

// DoltStopped — сервер остановился в at (по логу log).
func (c *Catalog) DoltStopped(at, log string) string { return fmt.Sprintf(c.DoltStoppedFmt, at, log) }

// DoltLastError — последняя ошибка лога сервера: время at и текст msg.
func (c *Catalog) DoltLastError(at, msg string) string {
	return fmt.Sprintf(c.DoltLastErrorFmt, at, msg)
}

// DoltStartFailed — bd dolt start завершился ошибкой msg.
func (c *Catalog) DoltStartFailed(msg string) string { return fmt.Sprintf(c.DoltStartFailedFmt, msg) }

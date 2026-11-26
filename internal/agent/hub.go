package agent

// Hub — всё, что нужно bdv: настройки из файла, аккаунты и Service.
type Hub struct {
	*Service
	path    string
	home    string
	cfg     Config
	loadErr error
	// Записи отправок по проектам: файл проекта читается при первом обращении и
	// заново после Reload и Record.
	dispDir string
	disp    map[string][]Dispatch
}

// NewHub читает настройки bdv (битый файл — умолчания и LoadErr).
func NewHub(getenv func(string) string, home string) *Hub {
	h := &Hub{Service: &Service{}, path: ConfigPath(getenv, home), home: home, dispDir: DispatchDir(getenv, home)}
	h.Reload()
	return h
}

// Reload перечитывает файл настроек (человек мог исправить битый файл, пока bdv
// открыт; ошибка чтения снова в ConfigErr) и забывает прочитанные записи отправок
// (их пишет и другой bdv того же проекта).
func (h *Hub) Reload() {
	h.cfg, h.loadErr = LoadConfig(h.path)
	h.disp = nil
}

// Record запоминает, куда отправлена задача, в файле её проекта.
func (h *Hub) Record(d Dispatch) error {
	err := SaveDispatch(DispatchFile(h.dispDir, d.Project), d)
	delete(h.disp, d.Project)
	return err
}

// Dispatches — записи отправок проекта project (от старых к новым).
func (h *Hub) Dispatches(project string) []Dispatch {
	if ds, ok := h.disp[project]; ok {
		return ds
	}
	ds, _ := LoadDispatches(DispatchFile(h.dispDir, project))
	if h.disp == nil {
		h.disp = map[string][]Dispatch{}
	}
	h.disp[project] = ds
	return ds
}

// Config — текущие настройки.
func (h *Hub) Config() Config { return h.cfg }

// ConfigErr — ошибка чтения файла настроек; nil — прочитан или его нет.
func (h *Hub) ConfigErr() error { return h.loadErr }

// SaveConfig записывает настройки; битый файл не перезаписывается (ошибка).
func (h *Hub) SaveConfig(c Config) error {
	if h.loadErr != nil {
		return h.loadErr
	}
	if err := SaveConfig(h.path, c); err != nil {
		return err
	}
	h.cfg = c
	return nil
}

// Accounts — аккаунты по настройкам и папкам в домашней.
func (h *Hub) Accounts() []Account { return Accounts(h.cfg, h.home) }

// AllAccounts — все аккаунты, со скрытыми (для настроек).
func (h *Hub) AllAccounts() []Account { return AllAccounts(h.cfg, h.home) }

// SetAccount сохраняет имя и скрытие аккаунта папки a.Dir.
func (h *Hub) SetAccount(a AccountConf) error {
	return h.SaveConfig(h.cfg.SetAccount(h.home, a.Dir, a.Name, a.Hidden))
}

// ConfigPath — файл настроек bdv.
func (h *Hub) ConfigPath() string { return h.path }

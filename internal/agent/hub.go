package agent

// Hub — всё, что нужно bdv: настройки из файла, аккаунты и Service.
type Hub struct {
	*Service
	path    string
	home    string
	cfg     Config
	loadErr error
}

// NewHub читает настройки bdv (битый файл — умолчания и LoadErr).
func NewHub(getenv func(string) string, home string) *Hub {
	h := &Hub{Service: &Service{}, path: ConfigPath(getenv, home), home: home}
	h.cfg, h.loadErr = LoadConfig(h.path)
	return h
}

// Reload перечитывает файл настроек: человек мог исправить битый файл, пока bdv
// открыт. Ошибка чтения снова в ConfigErr.
func (h *Hub) Reload() { h.cfg, h.loadErr = LoadConfig(h.path) }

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

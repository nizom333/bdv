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

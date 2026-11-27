package agent

import (
	"slices"

	"github.com/nizom333/bdv/internal/files"
)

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
	// all — AllAccounts: поиск ~/.claude-* (glob и stat) на каждую перерисовку карточки
	// не нужен; сбрасывается в Reload и при записи настроек.
	all []Account
}

// NewHub читает настройки bdv (битый файл — умолчания и LoadErr).
func NewHub(getenv func(string) string, home string) *Hub {
	h := &Hub{Service: &Service{}, path: files.ConfigPath(getenv, home), home: home, dispDir: files.StateDir(getenv, home)}
	h.DesktopDir = DesktopDir(getenv, home)
	h.Reload()
	return h
}

// Reload перечитывает файл настроек (человек мог исправить битый файл, пока bdv
// открыт; ошибка чтения снова в ConfigErr) и забывает прочитанные записи отправок
// (их пишет и другой bdv того же проекта).
func (h *Hub) Reload() {
	h.cfg, h.loadErr = LoadConfig(h.path)
	h.disp, h.all = nil, nil
}

// Record запоминает, куда отправлена задача, в файле её проекта.
func (h *Hub) Record(d Dispatch) error {
	err := SaveDispatch(DispatchFile(h.dispDir, d.Project), d)
	delete(h.disp, d.Project)
	return err
}

// Forget забывает закрытую сессию: записи проекта project о сессии d (аккаунт и
// SessionID или ID) уходят из файла.
func (h *Hub) Forget(project string, d Dispatch) error {
	p := DispatchFile(h.dispDir, project)
	ds, err := LoadDispatches(p)
	if err != nil {
		return err
	}
	var keep []Dispatch
	for _, x := range ds {
		if x.Account != d.Account || x.SessionID != d.SessionID || x.ID != d.ID {
			keep = append(keep, x)
		}
	}
	delete(h.disp, project)
	return writeDispatches(p, keep)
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
	h.cfg, h.all = c, nil
	return nil
}

// Accounts — видимые аккаунты.
func (h *Hub) Accounts() []Account {
	var out []Account
	for _, a := range h.AllAccounts() {
		if !a.Hidden {
			out = append(out, a)
		}
	}
	return out
}

// AllAccounts — все аккаунты, со скрытыми (для настроек); копия кеша.
func (h *Hub) AllAccounts() []Account {
	if h.all == nil {
		h.all = AllAccounts(h.cfg, h.home)
	}
	return slices.Clone(h.all)
}

// SetAccount сохраняет имя и скрытие аккаунта папки a.Dir.
func (h *Hub) SetAccount(a AccountConf) error {
	return h.SaveConfig(h.cfg.SetAccount(h.home, a.Dir, a.Name, a.Hidden))
}

// ConfigPath — файл настроек bdv.
func (h *Hub) ConfigPath() string { return h.path }

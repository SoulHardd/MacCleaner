package main

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

type Source struct {
	Name, Group, Detail string
	bundle, base        string
}

var sources = []Source{
	{"Google Chrome", "Браузеры", "HTTP-кеш", "com.google.Chrome", "Google/Chrome"},
	{"Safari", "Браузеры", "Сетевой кеш", "com.apple.Safari", "com.apple.Safari"},
	{"Firefox", "Браузеры", "HTTP-кеш", "org.mozilla.firefox", "Firefox/Profiles"},
	{"Microsoft Edge", "Браузеры", "HTTP-кеш", "com.microsoft.edgemac", "Microsoft Edge"},
	{"Brave", "Браузеры", "HTTP-кеш", "com.brave.Browser", "BraveSoftware/Brave-Browser"},
	{"Яндекс Браузер", "Браузеры", "HTTP-кеш", "ru.yandex.desktop.yandex-browser", "Yandex/YandexBrowser"},
	{"Arc", "Браузеры", "HTTP-кеш", "company.thebrowser.Browser", "company.thebrowser.Browser"},
	{"GoLand", "Среды разработки", "Индексы", "com.jetbrains.goland", "GoLand"},
	{"IntelliJ IDEA", "Среды разработки", "Индексы", "com.jetbrains.intellij", "IntelliJIdea"},
	{"PyCharm", "Среды разработки", "Индексы", "com.jetbrains.pycharm", "PyCharm"},
	{"WebStorm", "Среды разработки", "Индексы", "com.jetbrains.WebStorm", "WebStorm"},
	{"CLion", "Среды разработки", "Индексы", "com.jetbrains.CLion", "CLion"},
	{"Rider", "Среды разработки", "Индексы", "com.jetbrains.rider", "Rider"},
	{"Visual Studio Code", "Среды разработки", "Кеш интерфейса", "com.microsoft.VSCode", "Code"},
	{"Cursor", "Среды разработки", "Кеш интерфейса", "com.todesktop.230313mzl4w4u92", "Cursor"},
	{"Xcode", "Среды разработки", "Кеш модулей", "com.apple.dt.Xcode", "Xcode"},
}

func (a *App) Sources() []Source { return sources }

var chromeProfile = regexp.MustCompile(`^(Default|Profile [0-9]+)$`)
var ideVersion = regexp.MustCompile(`^[0-9]{4}\.[0-9]+(\.[0-9]+)?$`)

type Item struct {
	Name, Path, Reason, Blocked, Group string
	Optional                           bool
	Size                               int64
	bundle                             string
	stamp                              [32]byte
	isApp                              bool
}

type plan struct {
	Protected  []string
	ID         string
	Items      []Item
	Notes      []string
	app        bool
	exclusions []string
}

func newPlan(a *App) *plan {
	p := &plan{ID: fmt.Sprint(time.Now().UnixNano()), Items: []Item{}, Notes: []string{}, exclusions: a.exclusions}
	if a.settingsError != nil {
		p.Notes = append(p.Notes, "Не удалось прочитать исключения. Очистка отключена.")
	}
	return p
}

func under(path, dir string) bool {
	return dir == "/" || path == dir || strings.HasPrefix(path, dir+string(os.PathSeparator))
}

func (p *plan) excluded(path string) bool {
	path = strings.ToLower(path)
	for _, dir := range p.exclusions {
		dir = strings.ToLower(filepath.Clean(dir))
		if under(path, dir) || under(dir, path) {
			return true
		}
	}
	return false
}

// Fingerprint every descendant, including nested files whose edits do not
// change the parent directory's modification time. Never follow symlinks.
func inspect(path string, app bool) (int64, [32]byte, error) {
	var sum [32]byte
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return 0, sum, err
	}
	if real != path || !utf8.ValidString(path) {
		return 0, sum, errors.New("путь содержит ссылку или некорректное имя")
	}
	hash := sha256.New()
	var total int64
	var device int32
	err = filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		st := info.Sys().(*syscall.Stat_t)
		if path == file {
			device = st.Dev
		}
		if device != st.Dev {
			return errors.New("вложенный том")
		}
		if !app && (st.Uid != uint32(os.Getuid()) || (!info.IsDir() && !info.Mode().IsRegular())) {
			return errors.New("ссылка, специальный файл или другой владелец")
		}
		if info.Mode().IsRegular() {
			total += st.Blocks * 512
		}
		hash.Write([]byte(file))
		hash.Write([]byte{0})
		for _, n := range []uint64{uint64(st.Dev), st.Ino, uint64(st.Size), uint64(st.Ctimespec.Nano()), uint64(st.Mtimespec.Nano())} {
			var buf [8]byte
			binary.LittleEndian.PutUint64(buf[:], n)
			hash.Write(buf[:])
		}
		return nil
	})
	copy(sum[:], hash.Sum(nil))
	return total, sum, err
}

func (p *plan) add(name, path, reason, bundle string, app bool) {
	if bundle != "" {
		for _, current := range p.Items {
			if current.Path == path {
				return
			}
		}
	}
	if p.excluded(path) {
		p.Notes = append(p.Notes, name+" · в исключениях")
		return
	}
	size, stamp, err := inspect(path, app)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		p.Notes = append(p.Notes, name+" · "+err.Error())
		return
	}
	if size == 0 && !app {
		return
	}
	item := Item{Name: name, Path: path, Reason: reason, Size: size, stamp: stamp, bundle: bundle, isApp: app}
	item.Group = category(path, bundle, app)
	item.Optional = item.Group == "dev" || item.Group == "system" || item.Group == "ai"
	if busyOwner(bundle) {
		item.Blocked = "Закройте приложение и повторите поиск"
	}
	p.Items = append(p.Items, item)
}

func (p *plan) dirs(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		p.Notes = append(p.Notes, err.Error())
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

func (p *plan) scanSource(home string, s Source) {
	caches := filepath.Join(home, "Library/Caches")
	add := func(path string) { p.add(s.Name, path, s.Detail, s.bundle, false) }
	count := len(p.Items) + len(p.Notes)
	switch {
	case s.Name == "Safari":
		add(filepath.Join(caches, s.base, "fsCachedData"))
		add(filepath.Join(home, "Library/Containers/com.apple.Safari/Data/Library/Caches/com.apple.Safari/fsCachedData"))
	case s.Name == "Firefox":
		root := filepath.Join(caches, s.base)
		for _, dir := range p.dirs(root) {
			add(filepath.Join(root, dir, "cache2/entries"))
		}
	case s.Group == "Браузеры":
		root := filepath.Join(caches, s.base)
		for _, dir := range p.dirs(root) {
			if chromeProfile.MatchString(dir) {
				for _, leaf := range []string{"Cache/Cache_Data", "Code Cache/js", "Code Cache/wasm", "GPUCache"} {
					add(filepath.Join(root, dir, leaf))
				}
			}
		}
	case s.Name == "Xcode":
		add(filepath.Join(home, "Library/Developer/Xcode/DerivedData/ModuleCache.noindex"))
	case strings.HasPrefix(s.bundle, "com.jetbrains."):
		root := filepath.Join(caches, "JetBrains")
		for _, dir := range p.dirs(root) {
			if strings.HasPrefix(dir, s.base) && ideVersion.MatchString(strings.TrimPrefix(dir, s.base)) {
				add(filepath.Join(root, dir, "index"))
			}
		}
	default:
		for _, leaf := range []string{"GPUCache", "Code Cache", "Cache/Cache_Data", "DawnCache", "GraphiteDawnCache", "GPUPersistentCache", "DawnGraphiteCache", "DawnWebGPUCache", "ShaderCache"} {
			add(filepath.Join(home, "Library/Application Support", s.base, leaf))
		}
	}
	if count == len(p.Items)+len(p.Notes) {
		p.Notes = append(p.Notes, s.Name+" · подходящий кеш не найден")
	}
}

var desktopApps = []struct{ name, dir, id string }{
	{"Discord", "discord", "com.hnc.Discord"},
	{"Slack", "Slack", "com.tinyspeck.slackmacgap"},
	{"Postman", "Postman", "com.postmanlabs.mac"},
	{"Obsidian", "obsidian", "md.obsidian"},
	{"Codex", "Codex", "com.openai.codex"},
	{"Claude", "Claude", "com.anthropic.claudefordesktop"},
	{"Microsoft Teams", "Microsoft/Teams", "com.microsoft.teams"},
	{"Notion", "Notion", "notion.id"},
	{"Figma", "Figma", "com.figma.Desktop"},
	{"Spotify", "Spotify", "com.spotify.client"},
	{"Telegram", "Telegram Desktop", "org.telegram.desktop"},
}

func (p *plan) desktopCaches(home, bundle string) {
	for _, app := range desktopApps {
		if bundle != "" && !strings.EqualFold(bundle, app.id) {
			continue
		}
		for _, leaf := range []string{"GPUCache", "Code Cache", "Cache/Cache_Data", "DawnCache", "GraphiteDawnCache", "GPUPersistentCache", "DawnGraphiteCache", "DawnWebGPUCache", "ShaderCache"} {
			p.add(app.name, filepath.Join(home, "Library/Application Support", app.dir, leaf), "Кеш интерфейса", app.id, false)
		}
	}
}

func (a *App) Scan(selected []string) *plan {
	a.operations.Lock()
	defer a.operations.Unlock()
	p := newPlan(a)
	a.plans["clean"] = p
	if a.settingsError != nil {
		return p
	}
	for _, app := range []struct{ name, id string }{
		{"Музыка", "com.apple.Music"}, {"App Store", "com.apple.appstore"}, {"Карты", "com.apple.Maps"}, {"Подкасты", "com.apple.podcasts"},
	} {
		p.add(app.name, filepath.Join(a.home, "Library/Caches", app.id, "fsCachedData"), "Временные сетевые данные", app.id, false)
	}
	p.desktopCaches(a.home, "")
	p.extraCaches(a.home)
	logs := filepath.Join(a.home, "Library/Logs")
	cutoff := time.Now().Add(-30 * 24 * time.Hour)
	for _, dir := range []string{"DiagnosticReports", "Homebrew", "JetBrains", "Unity", "CrashReporter", "com.openai.codex", "Google", "npm", "Microsoft", "mole", "Discord", "Docker Desktop"} {
		root := filepath.Join(logs, dir)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() || !slices.Contains([]string{".log", ".ips", ".crash"}, filepath.Ext(path)) {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if info.ModTime().Before(cutoff) {
				p.add(d.Name(), path, "Журнал старше 30 дней", "", false)
			}
			return nil
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			p.Notes = append(p.Notes, err.Error())
		}
	}
	for _, source := range sources {
		if slices.Contains(selected, source.Name) {
			p.scanSource(a.home, source)
		}
	}
	slices.SortStableFunc(p.Items, func(i, j Item) int { return int(j.Size - i.Size) })
	return p
}

type Report struct {
	Moved       []string
	Failed      []string
	Size, Delta int64
}

func (a *App) Apply(kind, id string, indexes []int) (Report, error) {
	a.operations.Lock()
	defer a.operations.Unlock()
	p := a.plans[kind]
	if p == nil || p.ID != id || a.settingsError != nil || len(indexes) == 0 {
		return Report{}, errors.New("повторите поиск и выбор файлов")
	}
	chosen := make(map[int]bool)
	for _, idx := range indexes {
		if idx < 0 || idx >= len(p.Items) || p.Items[idx].Blocked != "" {
			return Report{}, errors.New("недопустимый выбор")
		}
		chosen[idx] = true
	}
	if p.app && (!chosen[0] || !p.Items[0].isApp) {
		return Report{}, errors.New("выберите приложение")
	}
	if p.app {
		found := false
		for _, app := range a.Applications() {
			if app.Path == p.Items[0].Path && app.ID == p.Items[0].bundle && !app.Helper && (!app.Shared || len(chosen) == 1) {
				found = true
			}
		}
		if !found {
			return Report{}, errors.New("установка изменилась, повторите проверку")
		}
	}
	delete(a.plans, kind)
	return execute(p, chosen, a.home, trash), nil
}

func execute(p *plan, chosen map[int]bool, home string, move func(string) error) Report {
	result := Report{Moved: []string{}, Failed: []string{}}
	_, before := diskSpace(home)
	for i, item := range p.Items {
		if !chosen[i] {
			continue
		}
		_, stamp, err := inspect(item.Path, item.isApp)
		switch {
		case err != nil || stamp != item.stamp || p.excluded(item.Path):
			err = errors.New("файл изменился или недоступен")
		case busyOwner(item.bundle):
			err = errors.New("приложение запущено")
		case item.isApp && appID(item.Path) != item.bundle:
			err = errors.New("изменился идентификатор приложения")
		default:
			err = move(item.Path)
		}
		if err != nil {
			result.Failed = append(result.Failed, item.Path+" · "+err.Error())
			if item.isApp {
				break
			}
		} else {
			result.Moved = append(result.Moved, item.Path)
			result.Size += item.Size
		}
	}
	_, after := diskSpace(home)
	result.Delta = int64(after) - int64(before)
	return result
}

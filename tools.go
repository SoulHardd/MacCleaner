package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) settingsPath() string {
	return filepath.Join(a.home, "Library/Application Support/MacCleaner/exclusions.json")
}

func (a *App) loadSettings() {
	data, err := os.ReadFile(a.settingsPath())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil {
		err = json.Unmarshal(data, &a.exclusions)
	}
	a.settingsError = err
}

func (a *App) Exclusions() ([]string, error) {
	a.operations.Lock()
	defer a.operations.Unlock()
	return a.exclusions, a.settingsError
}

func (a *App) EditExclusion(remove string) ([]string, error) {
	a.operations.Lock()
	defer a.operations.Unlock()
	if a.settingsError != nil {
		return nil, a.settingsError
	}
	paths := slices.Clone(a.exclusions)
	if remove == "" {
		path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: a.local("Исключить папку", "Exclude folder"), ShowHiddenFiles: true})
		if err != nil {
			return nil, err
		}
		if path == "" || slices.Contains(paths, path) {
			return paths, nil
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return nil, err
		}
		paths = append(paths, path)
	} else {
		paths = slices.DeleteFunc(paths, func(s string) bool { return s == remove })
	}
	file := a.settingsPath()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return nil, err
	}
	data, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "settings-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err = os.Rename(tmp.Name(), file); err != nil {
		return nil, err
	}
	a.exclusions = paths
	clear(a.plans)
	return paths, nil
}

type Application struct {
	Name, Path, ID          string
	Running, Shared, Helper bool
}

var validID = regexp.MustCompile(`^[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)+$`)

func (a *App) Applications() []Application {
	var apps []Application
	ids := make(map[string]int)
	running := strings.Split(runningIDs(), "\n")
	for _, root := range []string{"/Applications", filepath.Join(a.home, "Applications")} {
		entries, _ := os.ReadDir(root)
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasSuffix(entry.Name(), ".app") {
				continue
			}
			path := filepath.Join(root, entry.Name())
			id := appID(path)
			if !validID.MatchString(id) || strings.HasPrefix(strings.ToLower(id), "com.apple.") || id == "org.maccleaner.desktop" {
				continue
			}
			helper := false
			for _, dir := range []string{"Contents/Library/LaunchServices", "Contents/Library/SystemExtensions", "Contents/Library/LaunchDaemons", "Contents/Library/Extensions"} {
				children, _ := os.ReadDir(filepath.Join(path, dir))
				if len(children) > 0 {
					helper = true
				}
			}
			apps = append(apps, Application{Name: strings.TrimSuffix(entry.Name(), ".app"), Path: path, ID: id, Running: slices.Contains(running, id), Helper: helper})
			ids[strings.ToLower(id)]++
		}
	}
	for i := range apps {
		apps[i].Shared = ids[strings.ToLower(apps[i].ID)] > 1
	}
	slices.SortFunc(apps, func(i, j Application) int { return strings.Compare(strings.ToLower(i.Name), strings.ToLower(j.Name)) })
	return apps
}

func (a *App) UninstallPlan(path string) (*plan, error) {
	a.operations.Lock()
	defer a.operations.Unlock()
	delete(a.plans, "apps")
	for _, app := range a.Applications() {
		if app.Path != path {
			continue
		}
		p := newPlan(a)
		p.app = true
		a.plans["apps"] = p
		if a.settingsError != nil {
			return p, nil
		}
		for _, relative := range []string{"Application Support/" + app.ID, "Containers/" + app.ID, "Preferences/" + app.ID + ".plist", "Saved Application State/" + app.ID + ".savedState"} {
			path := filepath.Join(a.home, "Library", relative)
			if _, err := os.Lstat(path); err == nil {
				p.Protected = append(p.Protected, path)
			}
		}
		p.add(app.Name, path, "Пакет приложения", app.ID, true)
		if len(p.Items) == 0 {
			return p, nil
		}
		if app.Helper {
			p.Items[0].Blocked = "Есть системные компоненты. Используйте деинсталлятор разработчика."
		}
		if app.Shared {
			p.Notes = append(p.Notes, "Найдена другая копия с тем же идентификатором. Общие файлы сохранены.")
			return p, nil
		}
		// Only known URL cache and rendering subdirectories qualify. An
		// arbitrary app's cache root can include recovery or local history.
		for _, leaf := range []string{"fsCachedData", "GPUCache", "Code Cache", "Cache/Cache_Data"} {
			p.add(leaf, filepath.Join(a.home, "Library/Caches", app.ID, leaf), "Кеш · "+app.ID, app.ID, false)
		}
		p.desktopCaches(a.home, app.ID)
		for _, s := range sources {
			if strings.EqualFold(s.bundle, app.ID) {
				p.scanSource(a.home, s)
			}
		}
		logdir := filepath.Join(a.home, "Library/Logs", app.ID)
		entries, err := os.ReadDir(logdir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			p.Notes = append(p.Notes, err.Error())
		}
		for _, entry := range entries {
			if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".log") {
				p.add(entry.Name(), filepath.Join(logdir, entry.Name()), "Журнал · "+app.ID, app.ID, false)
			}
		}
		return p, nil
	}
	return nil, errors.New("приложение недоступно")
}

type DiskEntry struct {
	Path, Name string
	Size       int64
	Dir        bool
}
type Inventory struct {
	Path    string
	Entries []DiskEntry
	Skipped int
	Total   int64
}

func (a *App) Reveal(path string) error {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return errors.New("некорректный путь")
	}
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	reveal(path)
	return nil
}

type Process struct {
	Name string
	Load float64
}
type Diagnosis struct {
	High   []Process
	Agents []string
	Notes  []string
}

func (a *App) Diagnose() Diagnosis {
	var out Diagnosis
	for _, root := range []string{filepath.Join(a.home, "Library/LaunchAgents"), "/Library/LaunchAgents", "/Library/LaunchDaemons"} {
		entries, err := os.ReadDir(root)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			out.Notes = append(out.Notes, err.Error())
		}
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) == ".plist" {
				out.Agents = append(out.Agents, filepath.Join(root, entry.Name()))
			}
		}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	loads := map[string]float64{}
	for i := 0; i < 3; i++ {
		if i > 0 {
			time.Sleep(time.Second)
		}
		data, err := exec.CommandContext(ctx, "/bin/ps", "-axo", "pid=,pcpu=,comm=").Output()
		if err != nil {
			out.Notes = append(out.Notes, "Список процессов недоступен")
			return out
		}
		now := map[string]float64{}
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			cpu, err := strconv.ParseFloat(strings.ReplaceAll(fields[1], ",", "."), 64)
			if err != nil || cpu < 50 {
				continue
			}
			key := fields[0] + " " + filepath.Base(strings.Join(fields[2:], " "))
			previous, ok := loads[key]
			if ok || i == 0 {
				now[key] = previous + cpu
			}
		}
		loads = now
	}
	for key, sum := range loads {
		_, name, _ := strings.Cut(key, " ")
		out.High = append(out.High, Process{Name: name, Load: sum / 3})
	}
	slices.SortFunc(out.High, func(i, j Process) int { return int(j.Load - i.Load) })
	return out
}

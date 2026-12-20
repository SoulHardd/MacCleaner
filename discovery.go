package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func category(path, owner string, app bool) string {
	switch {
	case app:
		return "app"
	case strings.Contains(path, "/Library/Logs/"):
		return "logs"
	case strings.HasPrefix(owner, "tool:"):
		return "dev"
	case owner == "com.openai.codex" || owner == "com.anthropic.claudefordesktop":
		return "ai"
	}
	for _, s := range sources {
		if strings.EqualFold(s.bundle, owner) {
			if s.Group == "Браузеры" {
				return "browser"
			}
			return "ide"
		}
	}
	if strings.HasPrefix(owner, "com.apple.") {
		return "system"
	}
	return "cache"
}

// A command-line build can be running without a GUI. Treat an unavailable
// process list as busy, including during the final preflight.
func busyOwner(owner string) bool {
	if !strings.HasPrefix(owner, "tool:") {
		return isRunning(owner)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/ps", "-axo", "comm=").Output()
	if err != nil {
		return true
	}
	names := strings.Split(strings.TrimPrefix(owner, "tool:"), ",")
	for _, cmd := range strings.Split(string(out), "\n") {
		if slices.Contains(names, strings.ToLower(filepath.Base(strings.TrimSpace(cmd)))) {
			return true
		}
	}
	return false
}

func (p *plan) extraCaches(home string) {
	root := filepath.Join(home, "Library/Caches")
	rules := []struct{ name, owner, dir string }{
		{"Go", "tool:go,compile,link,go-build", "go-build"},
		{"pip", "tool:pip,pip3,python,python3", "pip/http-v2"},
		{"pip", "tool:pip,pip3,python,python3", "pip/http"},
		{"node-gyp", "tool:node-gyp,node,npm", "node-gyp"},
		{"Homebrew", "tool:brew,ruby", "Homebrew/downloads"},
		{"SwiftPM", "tool:swift,swift-build,xcodebuild", "org.swift.swiftpm/manifests"},
		{"Swift", "tool:swift,swift-frontend,xcodebuild", "swift-frontend"},
		{"Gradle", "tool:gradle,java", "Gradle/build-cache-1"},
		{"GeoServices", "com.apple.Maps", "GeoServices/Resources"},
		{"GeoServices", "com.apple.Maps", "GeoServices/RegionalResources"},
		{"macOS Help", "com.apple.helpviewer", "com.apple.helpd/Generated"},
		{"macOS Help", "com.apple.helpviewer", "com.apple.helpd/fsCachedData"},
		{"Modrinth", "com.modrinth.theseus", "ModrinthApp/WebKit/NetworkCache"},
	}
	for _, r := range rules {
		reason := "Временные сетевые данные"
		if strings.HasPrefix(r.owner, "tool:") {
			reason = "Кеш сборки или загрузок"
		}
		p.add(r.name, filepath.Join(root, r.dir), reason, r.owner, false)
	}
	p.add("npm", filepath.Join(home, ".npm/_cacache"), "Кеш загрузок", "tool:node,npm,npx", false)
	p.add("Gradle", filepath.Join(home, ".gradle/caches/build-cache-1"), "Кеш сборки", "tool:gradle,java", false)
	// Only named disposable subfolders. Never include a generic container,
	// a whole browser profile, or the root of an unknown app's cache.
	for _, id := range p.dirs(root) {
		if !validID.MatchString(id) || excludedProduct(id) {
			continue
		}
		for _, leaf := range []string{"fsCachedData", "WebKit/NetworkCache", "GPUCache", "Cache/Cache_Data"} {
			path := filepath.Join(root, id, leaf)
			if _, err := os.Lstat(path); err == nil {
				p.add(id, path, "Кеш приложения", id, false)
			}
		}
	}
	for _, id := range []string{"com.apple.AppStore", "com.apple.Music", "com.apple.iWork.Numbers", "com.apple.iWork.Pages", "com.apple.iWork.Keynote", "com.utmapp.UTM", "com.apple.mediaanalysisd", "com.apple.AvatarUI.AvatarPickerMemojiPicker", "com.apple.Preview"} {
		base := filepath.Join(home, "Library/Containers", id, "Data/Library/Caches")
		if id == "com.apple.mediaanalysisd" {
			p.add("Media Analysis", filepath.Join(base, id), "Кеш анализа медиа", id, false)
			continue
		}
		for _, dir := range p.dirs(base) {
			if dir != id && dir != "com.apple.WebKit.Networking" && dir != "com.apple.AvatarKit" {
				continue
			}
			for _, leaf := range []string{"fsCachedData", "WebKit/NetworkCache", "NetworkCache", "GPUCache"} {
				p.add(id, filepath.Join(base, dir, leaf), "Кеш приложения", id, false)
			}
		}
	}
}

func excludedProduct(id string) bool {
	for _, s := range sources {
		if strings.HasPrefix(strings.ToLower(id), strings.ToLower(s.bundle)) {
			return true
		}
	}
	for _, part := range []string{"safari", "chrome", "browser", "firefox", "chromium", "webkit", "edge", "brave", "jetbrains", "office", "word", "keychain", "password", "auth", "wallet", "passkit", "icloud", "backup"} {
		if strings.Contains(strings.ToLower(id), part) {
			return true
		}
	}
	return false
}

type diskScan struct {
	sync.Mutex
	cancel context.CancelFunc
	count  int
}

func (a *App) DiskProgress() int {
	a.disk.Lock()
	defer a.disk.Unlock()
	return a.disk.count
}
func (a *App) CancelDisk() {
	a.disk.Lock()
	defer a.disk.Unlock()
	if a.disk.cancel != nil {
		a.disk.cancel()
	}
}

func (a *App) Analyze(whole bool) (Inventory, error) {
	dir := "/"
	if !whole {
		path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: a.local("Измерить содержимое папки", "Analyze folder"), ShowHiddenFiles: true})
		if err != nil || path == "" {
			return Inventory{}, err
		}
		dir = path
	}
	a.disk.Lock()
	if a.disk.cancel != nil {
		a.disk.Unlock()
		return Inventory{}, errors.New("scan_busy")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.disk.cancel = cancel
	a.disk.count = 0
	a.disk.Unlock()
	defer func() { cancel(); a.disk.Lock(); a.disk.cancel = nil; a.disk.Unlock() }()
	return a.inventory(ctx, dir)
}

func skipVolume(path string) bool {
	switch path {
	case "/System/Volumes", "/Volumes", "/dev", "/net", "/Network", "/home", "/automount", "/private/var/run", "/private/var/vm":
		return true
	}
	return false
}

func (a *App) inventory(ctx context.Context, dir string) (Inventory, error) {
	result := Inventory{Path: dir}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return result, err
	}
	seen := map[[2]uint64]bool{}
	count := 0
	for _, entry := range entries {
		row := DiskEntry{Path: filepath.Join(dir, entry.Name()), Name: entry.Name(), Dir: entry.IsDir()}
		if entry.Type()&os.ModeSymlink != 0 || skipVolume(row.Path) {
			result.Skipped++
			continue
		}
		err := filepath.WalkDir(row.Path, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				result.Skipped++
				return nil
			}
			if d.IsDir() && skipVolume(path) {
				result.Skipped++
				return filepath.SkipDir
			}
			if !d.Type().IsRegular() {
				return nil
			}
			count++
			if count%512 == 0 {
				a.disk.Lock()
				a.disk.count = count
				a.disk.Unlock()
			}
			info, err := d.Info()
			if err != nil {
				result.Skipped++
				return nil
			}
			stat := info.Sys().(*syscall.Stat_t)
			if stat.Nlink > 1 {
				key := [2]uint64{uint64(stat.Dev), stat.Ino}
				if seen[key] {
					return nil
				}
				seen[key] = true
			}
			row.Size += stat.Blocks * 512
			return nil
		})
		if ctx.Err() != nil {
			return Inventory{}, nil
		}
		if err != nil {
			result.Skipped++
		}
		result.Total += row.Size
		result.Entries = append(result.Entries, row)
	}
	slices.SortFunc(result.Entries, func(i, j DiskEntry) int { return int(j.Size - i.Size) })
	return result, nil
}

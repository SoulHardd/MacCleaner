package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func fixture(t *testing.T, home, path string) string {
	t.Helper()
	full := filepath.Join(home, path)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("test data"), 0600); err != nil {
		t.Fatal(err)
	}
	return full
}

func testApp(t *testing.T) *App {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &App{home: home, plans: make(map[string]*plan)}
}

func TestOptionalCaches(t *testing.T) {
	a := testApp(t)
	chrome := filepath.Dir(fixture(t, a.home, "Library/Caches/Google/Chrome/Default/Cache/Cache_Data/data"))
	index := filepath.Dir(fixture(t, a.home, "Library/Caches/JetBrains/GoLand2026.2/index/data"))
	for _, s := range []string{"Library/Caches/JetBrains/GoLand2026.2/LocalHistory/chunk", "Library/Application Support/Google/Chrome/Default/Bookmarks", "Library/Application Support/Google/Chrome/Default/Login Data", "Library/Caches/Google/Chrome/Default/Storage/data", "Library/Containers/com.microsoft.Word/Data/AutoRecovery/draft", "Library/Logs/JetBrains/new.log"} {
		fixture(t, a.home, s)
	}
	if p := a.Scan(nil); len(p.Items) != 0 {
		t.Fatalf("default scan: %+v", p.Items)
	}
	if p := a.Scan([]string{"Google Chrome"}); len(p.Items) != 1 || p.Items[0].Path != chrome {
		t.Fatalf("Chrome: %+v", p)
	}
	if p := a.Scan([]string{"GoLand"}); len(p.Items) != 1 || p.Items[0].Path != index {
		t.Fatalf("GoLand: %+v", p)
	}
	a.exclusions = []string{filepath.Join(index, "data")}
	if p := a.Scan([]string{"GoLand"}); len(p.Items) != 0 {
		t.Fatal("excluded descendant was included")
	}
}

func TestChangesAndLinks(t *testing.T) {
	a := testApp(t)
	root := filepath.Join(a.home, "cache")
	file := fixture(t, root, "nested/content")
	p := newPlan(a)
	p.add("test", root, "", "", false)
	if len(p.Items) != 1 {
		t.Fatalf("missing fixture: %+v", p)
	}
	if err := os.WriteFile(file, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	result := execute(p, map[int]bool{0: true}, a.home, func(string) error { t.Fatal("moved changed item"); return nil })
	if len(result.Failed) != 1 {
		t.Fatal("missing failure")
	}
	if err := os.Symlink(file, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := inspect(root, false); err == nil {
		t.Fatal("accepted nested link")
	}
	if err := os.Symlink(root, filepath.Join(a.home, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := inspect(filepath.Join(a.home, "alias/nested"), false); err == nil {
		t.Fatal("accepted redirected parent")
	}
}

func TestExpiredAndInvalidPlans(t *testing.T) {
	a := testApp(t)
	file := fixture(t, a.home, "Library/Logs/Homebrew/activity.log")
	old := time.Now().Add(-31 * 24 * time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	first := a.Scan(nil)
	current := a.Scan(nil)
	if len(current.Items) != 1 || current.Items[0].Path != file {
		t.Fatal("old log missing")
	}
	if _, err := a.Apply("clean", first.ID, []int{0}); err == nil {
		t.Fatal("accepted expired plan")
	}
	if _, err := a.Apply("clean", current.ID, []int{2}); err == nil {
		t.Fatal("accepted invalid index")
	}
	current.Items[0].Blocked = "busy"
	if _, err := a.Apply("clean", current.ID, []int{0}); err == nil {
		t.Fatal("accepted blocked item")
	}
}

func TestUninstallScopeAndFailure(t *testing.T) {
	a := testApp(t)
	dir := filepath.Join(a.home, "Applications/Test.app")
	plist := fixture(t, dir, "Contents/Info.plist")
	if err := os.WriteFile(plist, []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>org.example.TestFixture</string></dict></plist>`), 0600); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Dir(fixture(t, a.home, "Library/Caches/org.example.TestFixture/fsCachedData/data"))
	fixture(t, a.home, "Library/Caches/org.example.TestFixture/LocalHistory/archive")
	fixture(t, a.home, "Library/Application Support/org.example.TestFixture/document")
	fixture(t, a.home, "Library/Group Containers/org.example.TestFixture/data")
	p, err := a.UninstallPlan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 2 || p.Items[0].Path != dir || p.Items[1].Path != cache {
		t.Fatalf("unexpected plan: %+v", p)
	}
	var visited []string
	failed := execute(p, map[int]bool{0: true, 1: true}, a.home, func(path string) error {
		visited = append(visited, path)
		return errors.New("denied")
	})
	if !slices.Equal(visited, []string{dir}) || len(failed.Failed) != 1 {
		t.Fatal("partial uninstall")
	}
	bin := filepath.Join(a.home, "test-trash")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	success := execute(p, map[int]bool{0: true, 1: true}, a.home, func(path string) error {
		return os.Rename(path, filepath.Join(bin, filepath.Base(path)))
	})
	if !slices.Equal(success.Moved, []string{dir, cache}) {
		t.Fatalf("unexpected result: %+v", success)
	}
}

func TestBrowserProfilesStayOutsideCleanup(t *testing.T) {
	for _, browser := range sources {
		if browser.Group != "Браузеры" {
			continue
		}
		t.Run(browser.Name, func(t *testing.T) {
			a := testApp(t)
			root := filepath.Join("Library/Caches", browser.base)
			leaf := "Profile 1/Cache/Cache_Data"
			if browser.Name == "Safari" {
				leaf = "fsCachedData"
			}
			if browser.Name == "Firefox" {
				leaf = "abc.default/cache2/entries"
			}
			cache := filepath.Dir(fixture(t, a.home, filepath.Join(root, leaf, "blob")))
			for _, file := range []string{"Bookmarks", "Login Data", "Cookies", "Sessions/current", "key4.db", "places.sqlite", "logins.json", "Storage/local", "AutoRecovery/draft"} {
				fixture(t, a.home, filepath.Join(root, "Profile 1", file))
				fixture(t, a.home, filepath.Join("Library/Application Support", browser.base, "Default", file))
			}
			if len(a.Scan(nil).Items) != 0 {
				t.Fatal("browser included without opt-in")
			}
			plan := a.Scan([]string{browser.Name})
			if len(plan.Items) != 1 || plan.Items[0].Path != cache || plan.Items[0].Group != "browser" {
				t.Fatalf("unexpected scope: %+v", plan)
			}
		})
	}
}

func TestDevelopmentCachesAndExclusions(t *testing.T) {
	a := testApp(t)
	fixture(t, a.home, "Library/Caches/pip/http-v2/a/b/example")
	fixture(t, a.home, "Library/Caches/pip/wheels/custom.whl")
	fixture(t, a.home, "Library/Caches/go-build/01/data")
	fixture(t, a.home, "Library/Caches/Unknown/User Documents/file")
	fixture(t, a.home, "Library/Caches/com.apple.helpd/Generated/file")
	a.exclusions = []string{filepath.Join(a.home, "Library/Caches/pip")}
	p := a.Scan(nil)
	if len(p.Items) != 2 {
		t.Fatalf("expected only Go and Help: %+v", p)
	}
	for _, item := range p.Items {
		if !item.Optional || item.Group != "dev" && item.Group != "system" {
			t.Fatal(item)
		}
	}
}

func TestUserCannotQuitUnknownOrReusedPID(t *testing.T) {
	a := testApp(t)
	if err := a.StopTask(-1, 0); err == nil {
		t.Fatal("accepted invalid PID")
	}
	if err := a.StopTask(os.Getpid(), 1); err == nil {
		t.Fatal("accepted own PID")
	}
	a.tasks.rows = map[int]Task{os.Getpid(): {Started: 7, CanStop: true}}
	if err := a.StopTask(os.Getpid(), 7); err == nil {
		t.Fatal("accepted stale PID")
	}
}

func TestDiskInventoryAndCancellation(t *testing.T) {
	a := testApp(t)
	first := fixture(t, a.home, "folder/file")
	if err := os.Link(first, filepath.Join(a.home, "copy")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a.home, filepath.Join(a.home, "loop")); err != nil {
		t.Fatal(err)
	}
	inventory, err := a.inventory(t.Context(), a.home)
	if err != nil {
		t.Fatal(err)
	}
	size, _, err := inspect(first, false)
	if err != nil || inventory.Total != size || inventory.Skipped == 0 {
		t.Fatalf("unexpected results: %+v", inventory)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	result, err := a.inventory(ctx, a.home)
	if err != nil || result.Path != "" {
		t.Fatal("partial result after cancellation")
	}
}

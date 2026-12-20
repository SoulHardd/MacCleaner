package main

/*
#cgo CFLAGS: -mmacosx-version-min=12.0
#cgo LDFLAGS: -framework Cocoa -framework IOKit -framework UniformTypeIdentifiers
#include "native.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"

	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

func take(p *C.char) string {
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func appID(path string) string {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	return take(C.appIdentifier(p))
}

func runningIDs() string { return take(C.runningIDs()) }
func isRunning(id string) bool {
	if id == "" {
		return false
	}
	for _, current := range strings.Split(runningIDs(), "\n") {
		if strings.EqualFold(current, id) || strings.HasPrefix(strings.ToLower(current), strings.ToLower(id)+".") {
			return true
		}
	}
	return false
}

func trash(path string) error {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	if message := take(C.trashPath(p)); message != "" {
		return errors.New(message)
	}
	return nil
}

func reveal(path string) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	C.showInFinder(p)
}

func (a *App) LoginSettings() { C.openLoginSettings() }

type Metrics struct {
	Indicator                                      string
	Time                                           int64
	Cores                                          int
	CPU, Temperature                               float64
	RAM, Used, Swap, Disk, Free                    uint64
	Battery, Cycles                                int
	External, Charging, Pinned                     bool
	Pressure, Thermal, Chip, Model, System, Sensor string
}

func diskSpace(path string) (uint64, uint64) {
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) != nil {
		return 0, 0
	}
	return s.Blocks * uint64(s.Bsize), s.Bavail * uint64(s.Bsize)
}

type monitor struct {
	sync.Mutex
	current Metrics
	prefs   Preferences
	history []Point
}

func (a *App) refresh() {
	a.live.Lock()
	defer a.live.Unlock()

	s := C.sampleSystem()
	disk, free := diskSpace(a.home)
	m := Metrics{Time: time.Now().UnixMilli(), Cores: runtime.NumCPU(),
		CPU: float64(s.cpu), Temperature: float64(s.temperature), RAM: uint64(s.memory), Used: uint64(s.used), Swap: uint64(s.swap),
		Disk: disk, Free: free, Battery: int(s.battery), Cycles: int(s.cycles), External: s.external != 0, Charging: s.charging != 0,
		Pinned: a.live.current.Pinned, Chip: C.GoString(&s.chip[0]), Model: C.GoString(&s.model[0]), System: C.GoString(&s.system[0]),
		Sensor:   C.GoString(&s.sensor[0]),
		Thermal:  map[int]string{0: "В норме", 1: "Повышенная", 2: "Высокая", 3: "Критическая"}[int(s.thermal)],
		Pressure: map[int]string{1: "В норме", 2: "Повышенное", 4: "Критическое"}[int(s.pressure)],
	}
	a.live.current = m
	a.live.history = append(a.live.history, Point{m.Time, m.CPU, ratio(m.Used, m.RAM), m.Temperature, float64(m.Battery), float64(m.Free) / 1e9})
	if len(a.live.history) > 1800 {
		a.live.history = a.live.history[1:]
	}
	if m.Pinned {
		m.updateMenu(a.live.prefs)
	}
}

func (a *App) Metrics() Metrics {
	a.live.Lock()
	defer a.live.Unlock()

	m := a.live.current
	m.Indicator = a.live.prefs.Metric
	return m
}

var runningApp atomic.Pointer[App]

//export goSelectMetric
func goSelectMetric(key *C.char) {
	a := runningApp.Load()
	if a == nil {
		return
	}
	metric := C.GoString(key)
	a.live.Lock()
	p := a.live.prefs
	p.Metric = metric
	a.configureLocked(p)
	a.live.Unlock()

}

func (a *App) startMonitor() {
	runningApp.Store(a)
	a.live.Lock()
	cfg := Preferences{Theme: "system", Language: "system", Metric: "cpu"}
	_ = json.Unmarshal([]byte(take(C.preferences())), &cfg)
	cfg.Pinned = C.menuEnabled() != 0
	a.live.current.Pinned = cfg.Pinned
	a.live.prefs = cfg.normalized()
	a.live.Unlock()

	a.refresh()
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
				a.refresh()
			}
		}
	}()
}

type Point struct {
	Time                        int64
	CPU, RAM, Heat, Power, Disk float64
}

func ratio(a, b uint64) float64 {
	if b == 0 {
		return -1
	}
	return 100 * float64(a) / float64(b)
}
func (a *App) History() []Point {
	a.live.Lock()
	defer a.live.Unlock()
	return slices.Clone(a.live.history)
}

type Preferences struct {
	Language, Theme, Metric string
	Glass, Pinned, English  bool
}

func (p Preferences) normalized() Preferences {
	if !slices.Contains([]string{"system", "en", "ru"}, p.Language) {
		p.Language = "system"
	}
	if !slices.Contains([]string{"system", "dark", "light", "darcula", "ocean"}, p.Theme) {
		p.Theme = "system"
	}
	if !slices.Contains([]string{"cpu", "ram", "disk", "heat", "power", "icon"}, p.Metric) {
		p.Metric = "cpu"
	}
	p.English = p.Language == "en" || p.Language == "system" && C.systemEnglish() != 0
	return p
}
func (a *App) Preferences() Preferences {
	a.live.Lock()
	defer a.live.Unlock()
	return a.live.prefs
}
func (a *App) local(ru, en string) string {
	if a.Preferences().English {
		return en
	}
	return ru
}
func flag(value bool) C.int {
	if value {
		return 1
	}
	return 0
}
func (a *App) Configure(p Preferences) Preferences {
	a.live.Lock()
	defer a.live.Unlock()
	return a.configureLocked(p)
}

func (a *App) configureLocked(p Preferences) Preferences {
	p = p.normalized()
	data, _ := json.Marshal(p)
	raw := C.CString(string(data))
	defer C.free(unsafe.Pointer(raw))
	C.savePreferences(raw)
	a.live.prefs = p
	a.live.current.Pinned = p.Pinned
	a.live.current.updateMenu(p)
	dark := flag(p.Theme != "light")
	if p.Theme == "system" {
		dark = -1
	}
	C.setGlass(flag(p.Glass), dark)
	return p
}

func (m Metrics) updateMenu(p Preferences) {
	tr := func(ru, en string) string {
		if p.English {
			return en
		}
		return ru
	}
	gb := tr("ГБ", "GB")
	cpu, heat, battery := "—", "—", "—"
	if m.CPU >= 0 {
		cpu = fmt.Sprintf("%.0f%%", m.CPU)
	}
	heatLabel := tr("Температура CPU", "CPU temperature")
	if strings.HasPrefix(m.Sensor, "PMU") {
		heatLabel = tr("Датчик PMU", "PMU sensor")
	}
	if m.Temperature > 0 {
		heat = fmt.Sprintf("%.0f °C", m.Temperature)
	}
	if m.Battery >= 0 {
		battery = fmt.Sprintf("%d%%", m.Battery)
	}
	memory := fmt.Sprintf("%.1f / %.0f %s", float64(m.Used)/(1<<30), float64(m.RAM)/(1<<30), gb)
	disk := fmt.Sprintf("%.1f %s", float64(m.Free)/1e9, gb)
	lines := []string{"CPU   " + cpu, tr("Память", "Memory") + "   " + memory, tr("Свободно", "Free space") + "   " + disk, heatLabel + "   " + heat, tr("Заряд", "Battery") + "   " + battery}
	idx := map[string]int{"ram": 1, "disk": 2, "heat": 3, "power": 4}[p.Metric]
	fraction := []float64{m.CPU, ratio(m.Used, m.RAM), ratio(m.Free, m.Disk), m.Temperature, float64(m.Battery)}[idx] / 100
	label := " " + []string{cpu, fmt.Sprintf("%.0f%%", ratio(m.Used, m.RAM)), disk, heat, battery}[idx]
	if p.Metric == "icon" {
		label = ""
	}
	title, items, metric := C.CString(label), C.CString(lines[idx]+"\n"+strings.Join(lines, "\n")), C.CString(p.Metric)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(items))
	defer C.free(unsafe.Pointer(metric))
	C.setMonitor(flag(p.Pinned), title, items, metric, C.double(fraction), flag(p.English))
}

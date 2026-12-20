package main

/*
#include "native.h"
#include <libproc.h>
#include <unistd.h>
#include <mach/mach_time.h>
#include <sys/resource.h>

typedef struct {
    uint64_t started, runtime, memory, read, written;
    int threads, uid, io;
    char path[PROC_PIDPATHINFO_MAXSIZE];
    char name[64];
} TaskSample;

static int sampleTask(int pid,TaskSample *out){
    struct proc_taskallinfo info;
    if(proc_pidinfo(pid,PROC_PIDTASKALLINFO,0,&info,sizeof(info))!=sizeof(info))return 0;
    out->started=info.pbsd.pbi_start_tvsec*1000000+info.pbsd.pbi_start_tvusec;
    out->uid=info.pbsd.pbi_uid;
    out->threads=info.ptinfo.pti_threadnum;
    out->memory=info.ptinfo.pti_resident_size;
    mach_timebase_info_data_t clock;
    mach_timebase_info(&clock);
    out->runtime=(info.ptinfo.pti_total_user+info.ptinfo.pti_total_system)*clock.numer/clock.denom;
    struct rusage_info_v2 usage={0};
    if(proc_pid_rusage(pid,RUSAGE_INFO_V2,(rusage_info_t*)&usage)==0){
        out->io=1;
        out->read=usage.ri_diskio_bytesread;
        out->written=usage.ri_diskio_byteswritten;
    }
    proc_pidpath(pid,out->path,sizeof(out->path));
    proc_name(pid,out->name,sizeof(out->name));
    return 1;
}
*/
import "C"

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type Task struct {
	PID, Threads                     int
	Name, IconPath                   string
	Started, Memory                  uint64
	CPU, Read, Write                 float64
	CanStop                          bool
	elapsed, readBytes, writtenBytes uint64
	path                             string
	io                               bool
}
type taskSampler struct {
	sync.Mutex
	when time.Time
	rows map[int]Task
}

func readTask(pid int) (Task, bool) {
	var s C.TaskSample
	if C.sampleTask(C.int(pid), &s) == 0 {
		return Task{}, false
	}
	path := C.GoString(&s.path[0])
	name := C.GoString(&s.name[0])
	if path != "" {
		name = filepath.Base(path)
	}
	if name == "" {
		return Task{}, false
	}
	row := Task{PID: pid, Name: name, Threads: int(s.threads), Started: uint64(s.started), Memory: uint64(s.memory),
		path: path, elapsed: uint64(s.runtime), readBytes: uint64(s.read), writtenBytes: uint64(s.written), io: s.io != 0, CPU: -1, Read: -1, Write: -1}
	if prefix, _, ok := strings.Cut(path, ".app/"); ok {
		row.IconPath = prefix + ".app"
	}
	// Limit quitting to this user's non-system programs. The PID and launch
	// timestamp are checked again after the confirmation dialog.
	row.CanStop = int(s.uid) == os.Getuid() && pid > 1 && pid != os.Getpid() && row.Started > 0 &&
		(under(path, "/Applications") || under(path, "/opt/homebrew") || under(path, "/usr/local") || (os.Getenv("HOME") != "" && under(path, os.Getenv("HOME")))) &&
		!strings.Contains(path, "/MacCleaner.app/") && !strings.Contains(path, "/Library/Apple/")
	return row, true
}
func (a *App) Tasks() []Task {
	a.tasks.Lock()
	defer a.tasks.Unlock()
	now := time.Now()
	interval := now.Sub(a.tasks.when)
	if interval > time.Second {
		capacity := int(C.proc_listallpids(nil, 0)) + 512
		pids := make([]C.int, capacity)
		n := int(C.proc_listallpids(unsafe.Pointer(&pids[0]), C.int(capacity*4)))
		current := make(map[int]Task)
		for _, id := range pids[:max(0, min(n, capacity))] {
			row, ok := readTask(int(id))
			if !ok {
				continue
			}
			old, ok := a.tasks.rows[row.PID]
			if ok && old.Started == row.Started && interval < 10*time.Second {
				if row.elapsed >= old.elapsed {
					row.CPU = float64(row.elapsed-old.elapsed) * 100 / float64(interval)
				}
				if old.io && row.io && row.readBytes >= old.readBytes && row.writtenBytes >= old.writtenBytes {
					row.Read = float64(row.readBytes-old.readBytes) / interval.Seconds()
					row.Write = float64(row.writtenBytes-old.writtenBytes) / interval.Seconds()
				}
			}
			current[row.PID] = row
		}
		a.tasks.rows = current
		a.tasks.when = now
	}
	out := make([]Task, 0, len(a.tasks.rows))
	for _, row := range a.tasks.rows {
		out = append(out, row)
	}
	return out
}

func (a *App) StopTask(pid int, started uint64) error {
	a.tasks.Lock()
	defer a.tasks.Unlock()
	if pid <= 1 || pid == os.Getpid() {
		return errors.New("stop_unavailable")
	}
	selected, known := a.tasks.rows[pid]
	current, ok := readTask(pid)
	if !known || !ok || !selected.CanStop || !current.CanStop || started != selected.Started || current.Started != started || selected.path != current.path {
		return errors.New("stop_unavailable")
	}
	if current.IconPath != "" {
		switch C.requestQuit(C.int(pid)) {
		case 1:
			return nil
		case -1:
			return errors.New("quit_denied")
		}
	}
	return syscall.Kill(pid, syscall.SIGTERM)
}

func (a *App) AppIcon(path string) string {
	if !filepath.IsAbs(path) || !strings.HasSuffix(path, ".app") || strings.ContainsRune(path, 0) {
		return ""
	}
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	return take(C.iconData(p))
}

package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	args := os.Args[1:]
	switch {
	case filepath.Base(os.Args[0]) == "k3s":
		watch(args)
	case len(args) == 2 && args[0] == "find":
		find(args[1])
	case len(args) == 4 && args[0] == "wait":
		wait(args[1], args[2], args[3])
	default:
		log.Fatal("usage: observer find DIRECTORY | observer wait PID START_TICKS ARCHIVE")
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func timestamp() string {
	now := time.Now()
	return fmt.Sprintf("%d.%06d", now.Unix(), now.Nanosecond()/1000)
}

type writer struct{ parent, start string }

func archiveWriter(pid, archive string) (writer, bool) {
	proc := "/proc/" + pid
	stdout, err := os.Readlink(proc + "/fd/1")
	if err != nil || stdout != archive {
		return writer{}, false
	}
	stat, err := os.ReadFile(proc + "/stat")
	if err != nil {
		return writer{}, false
	}
	// comm may itself contain spaces and parentheses. Fields 4 and 22 follow it.
	line := string(stat)
	fields := strings.Fields(line[strings.LastIndexByte(line, ')')+1:])
	return writer{fields[1], fields[19]}, true
}

func find(directory string) {
	archives, err := filepath.Glob(filepath.Join(directory, "tenkai-build-*", "image.tar"))
	check(err)
	if len(archives) != 1 {
		return
	}
	// The redirecting shell also holds stdout open. Only the leaf is the exec stream.
	entries, err := os.ReadDir("/proc")
	check(err)
	writers := map[string]writer{}
	parents := map[string]bool{}
	for _, entry := range entries {
		pid := entry.Name()
		if _, err := strconv.Atoi(pid); err != nil {
			continue
		}
		if w, ok := archiveWriter(pid, archives[0]); ok {
			writers[pid] = w
			parents[w.parent] = true
		}
	}
	for parent := range parents {
		delete(writers, parent)
	}
	if len(writers) == 1 {
		for pid, w := range writers {
			fmt.Println(pid, w.start, timestamp(), archives[0])
		}
	}
}

func wait(pid, ticks, archive string) {
	id, err := strconv.Atoi(pid)
	check(err)
	process, err := os.FindProcess(id)
	check(err)
	defer process.Release()
	// Pin the pidfd before rechecking identity. This process is not our child.
	check(process.WithHandle(func(fd uintptr) {
		if w, ok := archiveWriter(pid, archive); !ok || w.start != ticks {
			log.Fatal("The BuildKit stream changed before enrollment")
		}
		poll, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
		check(err)
		defer syscall.Close(poll)
		check(syscall.EpollCtl(poll, syscall.EPOLL_CTL_ADD, int(fd), &syscall.EpollEvent{Events: syscall.EPOLLIN}))
		for {
			_, err := syscall.EpollWait(poll, make([]syscall.EpollEvent, 1), -1)
			if err != syscall.EINTR {
				check(err)
				break
			}
		}
	}))
	fmt.Println(timestamp())
}

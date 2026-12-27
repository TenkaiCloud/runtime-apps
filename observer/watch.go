package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

func watch(args []string) {
	path, err := os.Executable()
	check(err)
	data, err := os.ReadFile(path + ".json")
	check(err)
	var config struct {
		Binary, Marker, Controller, Query string
		Args                              []string
	}
	check(json.Unmarshal(data, &config))
	// Only the first exact match claims the fault. Pass every other command through unchanged.
	if slices.Equal(args, config.Args) {
		err = os.Mkdir(config.Marker, 0700)
		if err == nil {
			state, err := exec.Command(config.Binary, args[0], args[1], args[2], "get", config.Controller, "-o", config.Query).Output()
			check(err)
			interrupt(config.Binary, args, strings.TrimSpace(string(state)), config.Marker+"/result")
			return
		}
		if !os.IsExist(err) {
			check(err)
		}
	}
	check(syscall.Exec(config.Binary, append([]string{config.Binary}, args...), os.Environ()))
}

func interrupt(binary string, args []string, state, result string) {
	cmd := exec.Command(binary, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	check(cmd.Start())
	pid := cmd.Process.Pid
	time.Sleep(500 * time.Millisecond)
	sent := "none"
	// K3s rewrites argv. A completed child has an empty cmdline and cannot be reused before Wait.
	if strings.HasSuffix(state, ":3") {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		check(err)
		title, _, _ := strings.Cut(string(data), "\x00")
		if filepath.Base(strings.TrimSpace(title)) == "kubectl" {
			check(cmd.Process.Signal(syscall.SIGTERM))
			sent = timestamp() + " SIGTERM"
		}
	}
	if err := cmd.Wait(); cmd.ProcessState == nil {
		check(err)
	}
	status := cmd.ProcessState.ExitCode()
	if status < 0 {
		status = -int(cmd.ProcessState.Sys().(syscall.WaitStatus).Signal())
	}
	proof := fmt.Sprintln(timestamp(), state, pid, strings.Join(args, " "), sent, "exit", status)
	check(os.WriteFile(result, []byte(proof), 0600))
	if status < 0 {
		// Raise on this thread so Exit cannot race delivery on another Go thread.
		check(syscall.Tgkill(os.Getpid(), syscall.Gettid(), syscall.Signal(-status)))
		os.Exit(128 - status)
	}
	os.Exit(status)
}

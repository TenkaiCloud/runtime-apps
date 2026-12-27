package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func main() {
	if err := writeTraffic(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func writeTraffic(args []string) error {
	if len(args) > 0 && args[0] == "endpoint" {
		return endpoint(args[1:])
	}
	if len(args) == 3 && args[0] == "dns" {
		seconds, err := strconv.Atoi(args[2])
		if err != nil || seconds < 1 {
			return errors.New("expected dns HOST SECONDS")
		}
		if _, err := exec.LookPath("getent"); err != nil {
			return err
		}
		for end := time.Now().Add(time.Duration(seconds) * time.Second); time.Now().Before(end); {
			outcome := "resolved"
			if err := exec.Command("getent", "ahostsv4", args[1]).Run(); err != nil {
				outcome = "unresolved"
			}
			fmt.Println(time.Now().UnixMilli(), outcome)
			time.Sleep(500 * time.Millisecond)
		}
		return nil
	}
	if len(args) != 4 && !(len(args) == 3 && args[0] == "continuous") {
		return errors.New("expected MODE HOST FIRST SECONDS, read-* HOST SECONDS UNTIL or continuous HOST SECONDS")
	}
	mode, host := args[0], args[1]
	if mode == "continuous" && len(args) != 3 {
		return errors.New("expected continuous HOST SECONDS")
	}
	reading := mode == "read-instance" || mode == "read-notes"
	first, duration := 1, args[2]
	if !reading && mode != "continuous" {
		n, err := strconv.Atoi(args[2])
		if err != nil || n < 1 {
			return errors.New("expected a positive first number")
		}
		first, duration = n, args[3]
	}
	seconds, err := strconv.Atoi(duration)
	if err != nil || seconds < 1 {
		return errors.New("expected a positive duration in seconds")
	}
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	password := strings.TrimSuffix(string(input), "\n")
	if password == "" || strings.ContainsAny(password, "\r\n\x00") {
		return errors.New("expected a single password on stdin")
	}

	var client string
	switch mode {
	case "postgresql", "read-instance", "read-notes", "continuous":
		client = "psql"
	case "mysql", "mysql-pair", "move-mysql":
		client = "mysql"
	case "move-mariadb":
		client = "mariadb"
	case "move-redis":
		client = "redis-cli"
	case "move-valkey":
		client = "valkey-cli"
	default:
		return fmt.Errorf("unknown traffic mode %q", mode)
	}
	if _, err := exec.LookPath(client); err != nil {
		return err
	}
	var options string
	if client == "mysql" || client == "mariadb" {
		file, err := os.CreateTemp("", "traffic-")
		if err != nil {
			return err
		}
		options = file.Name()
		defer os.Remove(options)
		_, err = fmt.Fprintf(file, "[client]\nuser=tenkai\npassword=%q\n", password)
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}

	end := time.Now().Unix() + int64(seconds)
	found := 0
	for n := first; time.Now().Unix() < end && found < 3; n++ {
		if _, err := os.Stat("/tmp/tenkai-stop"); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return err
		}
		// Continuous Backup counts only returned serials. It uses libpq's default TLS
		// mode and a connection timeout, without a deadline on the INSERT.
		if mode == "continuous" {
			cmd := postgresCommand(context.Background(), host, password, "INSERT INTO tenkai_runtime_writes DEFAULT VALUES RETURNING n", false)
			cmd.Stdout = os.Stdout
			_ = cmd.Run()
			time.Sleep(200 * time.Millisecond)
			continue
		}
		started := time.Now().UnixMilli()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if reading {
			sql := "SELECT host(inet_server_addr())"
			if mode == "read-notes" {
				sql = "SELECT body FROM notes"
			}
			output, err := postgresCommand(ctx, host, password, sql, true).Output()
			ended := time.Now().UnixMilli()
			cancel()
			if err != nil {
				fmt.Printf("%d %d none\n", started, ended)
			} else {
				answer := strings.TrimRight(string(output), "\n")
				fmt.Printf("%d %d read %s\n", started, ended, answer)
				if answer == args[3] {
					found++
				}
			}
			time.Sleep(200 * time.Millisecond)
			continue
		}
		var cmd *exec.Cmd
		switch client {
		case "psql":
			cmd = postgresCommand(ctx, host, password, fmt.Sprintf("INSERT INTO writes VALUES (%d); SELECT host(inet_server_addr())", n), true)
		case "redis-cli", "valkey-cli":
			cmd = exec.CommandContext(ctx, client, "--raw", "-h", host, "--user", "tenkai", "SADD", "tenkai:writes", strconv.Itoa(n))
			cmd.Env = append(os.Environ(), "REDISCLI_AUTH="+password)
		default:
			args := []string{"--defaults-extra-file=" + options, "--host", host, "--protocol=tcp", "--database=app", "--connect-timeout=2", "--batch", "--skip-column-names"}
			if client == "mariadb" {
				args = append(args, "--skip-ssl")
			} else {
				args = append(args, "--get-server-public-key")
			}
			sql := fmt.Sprintf("INSERT INTO writes VALUES (%d)", n)
			switch mode {
			case "mysql":
				args = append(args, "--ssl-mode=DISABLED")
				sql = fmt.Sprintf("INSERT INTO writes VALUES (%d, 'w', @@hostname); SELECT @@hostname", n)
			case "mysql-pair":
				args = append(args, "--ssl-mode=DISABLED")
				sql = fmt.Sprintf("START TRANSACTION; INSERT INTO entries VALUES (%d); INSERT INTO postings VALUES (%d); COMMIT", n, n)
			}
			cmd = exec.CommandContext(ctx, client, append(args, "--execute", sql)...)
		}
		output, err := cmd.CombinedOutput()
		ended := time.Now().UnixMilli()
		timedOut := ctx.Err() == context.DeadlineExceeded
		cancel()
		answer, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
		status, detail := "confirmed", "-"
		switch {
		case timedOut:
			status = "unanswered"
		case err != nil || ((client == "redis-cli" || client == "valkey-cli") && answer != "1"):
			status, detail = "refused", strings.ReplaceAll(answer, password, "[redacted]")
		case mode == "postgresql" || mode == "mysql":
			detail = answer
		}
		if _, err := fmt.Printf("%d %d %d %s %s\n", n, started, ended, status, detail); err != nil {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

func postgresCommand(ctx context.Context, host, password, sql string, requireTLS bool) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "psql", "--host", host, "--username", "tenkai", "--dbname", "app",
		"--no-password", "--quiet", "--tuples-only", "--no-align", "--command", sql)
	cmd.Env = append(os.Environ(), "PGPASSWORD="+password, "PGCONNECT_TIMEOUT=2")
	if requireTLS {
		cmd.Env = append(cmd.Env, "PGSSLMODE=require")
	}
	return cmd
}

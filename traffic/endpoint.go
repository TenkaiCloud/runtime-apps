package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func endpoint(args []string) error {
	if len(args) != 4 && len(args) != 8 {
		return errors.New("usage: traffic endpoint s3 HOST BUCKET REGION SEED PREFIX STOP DURATION | traffic endpoint mysql|postgresql read|write HOST DURATION")
	}
	duration, err := time.ParseDuration(args[len(args)-1])
	if err != nil || duration <= 0 {
		return errors.New("expected a positive duration")
	}
	switch {
	case len(args) == 8 && args[0] == "s3":
		s3 := storageEndpoint{host: args[1], bucket: args[2], region: args[3], seed: args[4], prefix: args[5], ca: "/srv/tenkai/https-readiness/ca.crt", port: "443"}
		return s3.run(args[6], duration)
	case len(args) == 4 && (args[0] == "mysql" || args[0] == "postgresql") && (args[1] == "read" || args[1] == "write"):
		stream := endpointStream{kind: args[1], command: func(ctx context.Context, seq int) *exec.Cmd {
			return endpointSQL(ctx, args[0], args[1], args[2], seq)
		}}
		return recordEndpoint("/tmp/requests.log", "/tmp/tenkai-stop", "/tmp/tenkai-done", duration, stream)
	default:
		return errors.New("invalid endpoint mode")
	}
}

func endpointSQL(ctx context.Context, engine, kind, host string, seq int) *exec.Cmd {
	sql := "SELECT COALESCE(MAX(n), 0) FROM writes"
	if engine == "mysql" {
		if kind == "write" {
			sql = fmt.Sprintf("INSERT INTO writes VALUES (%d, 'w', @@hostname); SELECT @@hostname", seq)
		}
		return exec.CommandContext(ctx, "mysql", "--defaults-extra-file=/tmp/credentials", "--host", host,
			"--ssl-mode=DISABLED", "--get-server-public-key", "--connect-timeout", "2", "--batch", "--skip-column-names", "--execute", sql, "app")
	}
	if kind == "write" {
		sql = fmt.Sprintf("INSERT INTO writes VALUES (%d); SELECT host(inet_server_addr())", seq)
	}
	cmd := exec.CommandContext(ctx, "psql", "host="+host+" user=tenkai dbname=app sslmode=require connect_timeout=2",
		"--no-password", "--quiet", "--tuples-only", "--no-align", "--command", sql)
	cmd.Env = append(os.Environ(), "PGPASSFILE=/tmp/credentials")
	return cmd
}

type storageEndpoint struct {
	host, port, bucket, region, seed, prefix, ca string
}

func (s storageEndpoint) run(stop string, duration time.Duration) error {
	var streams []endpointStream
	for _, worker := range []int{1, 2} {
		for _, kind := range []string{"put", "get"} {
			streams = append(streams, endpointStream{kind: kind, offset: worker * 100000, seed: s.seed, command: func(ctx context.Context, seq int) *exec.Cmd {
				return s.curl(ctx, kind, worker, seq)
			}})
		}
	}
	return recordEndpoint(s.prefix+".log", stop, s.prefix+".done", duration, streams...)
}

func (s storageEndpoint) curl(ctx context.Context, kind string, worker, seq int) *exec.Cmd {
	address := s.host + ":" + s.port
	args := []string{"--disable", "--config", s.prefix + ".credentials", "--cacert", s.ca, "--silent", "--show-error",
		"--retry", "0", "--connect-timeout", "2", "--max-time", "5", "--write-out", "\n%{http_code}",
		"--aws-sigv4", "aws:amz:" + s.region + ":s3", "--resolve", address + ":127.0.0.1"}
	body, object := "", "seed-read.txt"
	if kind == "put" {
		body = fmt.Sprintf("probe-%d-%d", worker, seq)
		object = body + ".txt"
		args = append(args, "--request", "PUT", "--data-binary", body)
	}
	args = append(args, "--header", fmt.Sprintf("x-amz-content-sha256: %x", sha256.Sum256([]byte(body))), "https://"+address+"/"+s.bucket+"/"+object)
	return exec.CommandContext(ctx, "curl", args...)
}

type endpointStream struct {
	kind, seed string
	offset     int
	command    func(context.Context, int) *exec.Cmd
}

func recordEndpoint(path, stop, done string, duration time.Duration, streams ...endpointStream) error {
	log, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	end := time.Now().Add(duration)
	results := make(chan error)
	for _, stream := range streams {
		go func() { results <- stream.run(log, stop, end) }()
	}
	for range streams {
		err = errors.Join(err, <-results)
	}
	if err = errors.Join(err, log.Close()); err != nil {
		return err
	}
	return os.WriteFile(done, nil, 0600)
}

func (s endpointStream) run(log *os.File, stop string, end time.Time) error {
	for seq := 1; time.Now().Before(end); seq++ {
		if _, err := os.Stat(stop); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return err
		}
		started := time.Now().UnixMilli()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := s.command(ctx, seq)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		output, err := cmd.Output()
		ended := time.Now().UnixMilli()
		cancel()
		if cmd.ProcessState == nil {
			return err
		}
		status := cmd.ProcessState.ExitCode()
		if err != nil && ctx.Err() == context.DeadlineExceeded {
			status = 124
		}
		result, detail := s.response(status, string(output), stderr.String())
		if _, err := fmt.Fprintf(log, "%s %d %d %d %s %s\n", s.kind, s.offset+seq, started, ended, result, detail); err != nil {
			return err
		}
	}
	return nil
}

func (s endpointStream) response(status int, output, diagnostic string) (string, string) {
	failure := fmt.Sprintf("exit=%d", status)
	if s.kind == "get" || s.kind == "put" {
		body, code := "", "000"
		if i := strings.LastIndexByte(output, '\n'); i >= 0 {
			body, code = output[:i], output[i+1:]
		}
		if status == 0 && code == "200" {
			if s.kind == "get" && body != s.seed {
				return "fail", "exit=0 http=200 wrong seed"
			}
			return "ok", code
		}
		failure += " http=" + code
	} else if status == 0 {
		return "ok", fmt.Sprintf("%.80s", strings.Join(strings.Fields(output), " "))
	}
	return "fail", fmt.Sprintf("%s %.120s", failure, strings.Join(strings.Fields(diagnostic), " "))
}

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/lib/pq"
)

var previewName = regexp.MustCompile(`^pr_[0-9]+_[a-f0-9]{8}$`)

func receipt(args []string) error {
	deny := len(args) == 4 && args[0] == "deny" && previewName.MatchString(args[1])
	if !deny && !(len(args) == 1 && (args[0] == "seed" || args[0] == "read")) {
		return errors.New("usage: ledger receipt seed|read|deny OTHER_DATABASE BASE_PG_HOST BASE_MYSQL_HOST")
	}
	pg, err := url.Parse(os.Getenv("PG_URL"))
	if err != nil || !previewName.MatchString(pg.User.Username()) {
		return errors.New("invalid PG_URL")
	}
	name := pg.User.Username()
	my, err := url.Parse(os.Getenv("MYSQL_URL"))
	if err != nil || my.User.Username() != name || pg.Path != "/"+name || my.Path != pg.Path {
		return errors.New("both bindings must name the preview role and database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// The application uses the private service network, like the default Node client.
	query := pg.Query()
	if !query.Has("sslmode") {
		query.Set("sslmode", "disable")
	}
	pg.RawQuery = query.Encode()
	db, err := sql.Open("postgres", pg.String())
	if err != nil {
		return err
	}
	defer db.Close()
	password, _ := my.User.Password()
	mysql := func(database, statement string) (string, error) {
		cmd := exec.CommandContext(ctx, "mysql", "--no-defaults", "--batch", "--skip-column-names",
			"--protocol=TCP", "--get-server-public-key", "--host", my.Hostname(), "--port", my.Port(),
			"--user", name, "--database", database, "--execute", statement)
		cmd.Env = []string{"MYSQL_PWD=" + password}
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if args[0] == "seed" {
		for _, statement := range []string{"CREATE TABLE receipt (id varchar(64))", "INSERT INTO receipt VALUES ('" + name + "')"} {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				return err
			}
			if out, err := mysql(name, statement); err != nil {
				return fmt.Errorf("mysql seed: %w: %s", err, out)
			}
		}
	}
	const read = "SELECT id FROM receipt"
	var id string
	if err := db.QueryRowContext(ctx, read).Scan(&id); err != nil {
		return err
	}
	otherID, err := mysql(name, read)
	if err != nil {
		return fmt.Errorf("mysql read: %w: %s", err, otherID)
	}
	if id != name || otherID != name {
		return fmt.Errorf("unexpected receipt: postgres=%q mysql=%q", id, otherID)
	}
	if deny {
		pg.Path = "/" + args[1]
		peer, err := sql.Open("postgres", pg.String())
		if err != nil {
			return err
		}
		defer peer.Close()
		var denied *pq.Error
		if err := peer.PingContext(ctx); !errors.As(err, &denied) || denied.Code != "42501" {
			return fmt.Errorf("expected PostgreSQL 42501, got %v", err)
		}
		if out, err := mysql(args[1], "SELECT 1"); err == nil || !strings.HasPrefix(out, "ERROR 1044 (") {
			return fmt.Errorf("expected MySQL 1044, got %s", out)
		}
		// Resolve first. A DNS failure or connection refusal is not a policy drop.
		for i, port := range []string{pg.Port(), my.Port()} {
			ips, err := net.DefaultResolver.LookupHost(ctx, args[i+2])
			if err != nil {
				return err
			}
			address := net.JoinHostPort(ips[0], port)
			conn, err := net.DialTimeout("tcp", address, 3*time.Second)
			if err == nil {
				conn.Close()
				return fmt.Errorf("base reachable: %s", address)
			}
			var networkError net.Error
			if !errors.As(err, &networkError) || !networkError.Timeout() {
				return err
			}
		}
	}
	fmt.Println(name)
	return nil
}

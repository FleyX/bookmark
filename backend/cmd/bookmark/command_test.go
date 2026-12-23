package main

import (
	"strings"
	"testing"

	"github.com/FleyX/bookmark"
)

func TestParseSource(t *testing.T) {
	args := strings.Fields("migrate preflight --mysql-host localhost --mysql-port 3306 --mysql-database bookmark --mysql-user secret")
	src, err := parseSource(args)
	if err != nil || src.Host != "localhost" || src.Port != 3306 || src.Database != "bookmark" || src.User != "secret" {
		t.Fatal("expected valid source options")
	}
	for _, bad := range [][]string{
		nil, args[:1], args[:2], args[:8], append(args, "--password=secret"),
		append(args, "secret"), append(args, "--mysql-port=secret"), append(args, "--mysql-port=65536"),
	} {
		if _, err := parseSource(bad); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("expected sanitized usage error")
		}
	}
	for _, action := range []string{"preflight", "transfer"} {
		args[1] = action
		for _, version := range []string{"1.6.0", "2.0.0-dev", "2.0.1", " 2.0.0"} {
			err := runCommand(t.Context(), args, bookmark.Release{AppVersion: version, PluginVersion: "2.0.0"})
			if err == nil || !strings.Contains(err.Error(), "网页版版本号") {
				t.Fatal("wrong web version must fail before reading credentials")
			}
		}
	}
}

func TestPasswordFromEnvironment(t *testing.T) {
	for _, value := range []string{"", " spaced :@/? "} {
		t.Setenv("BOOKMARK_MYSQL_PASSWORD", value)
		if password, err := mysqlPassword(t.Context()); err != nil || password != value {
			t.Fatal("environment password must be used as-is")
		}
	}
}

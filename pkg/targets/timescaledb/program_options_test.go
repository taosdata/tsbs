package timescaledb

import (
	"fmt"
	"testing"
)

func TestNormalizeConnectString(t *testing.T) {
	cases := []struct {
		desc string
		in   string
		want string
	}{
		{"unchanged", "sslmode=disable", "sslmode=disable"},
		{"describe", "sslmode=disable statement_cache_mode=describe",
			"sslmode=disable default_query_exec_mode=cache_describe"},
		{"prepare", "statement_cache_mode=prepare sslmode=disable",
			"default_query_exec_mode=cache_statement sslmode=disable"},
		{"exec", "statement_cache_mode=exec", "default_query_exec_mode=exec"},
		{"explicit v5 option wins", "statement_cache_mode=describe default_query_exec_mode=exec",
			"default_query_exec_mode=exec"},
		{"unknown legacy value dropped", "statement_cache_mode=wat sslmode=disable",
			"sslmode=disable"},
	}
	for _, c := range cases {
		if got := NormalizeConnectString(c.in); got != c.want {
			t.Errorf("%s: got %q want %q", c.desc, got, c.want)
		}
	}
}

func TestGetConnectString(t *testing.T) {
	wantHost := "localhost"
	wantDB := "benchmark"
	wantUser := "postgres"
	wantPort := "5432"
	want := fmt.Sprintf("host=%s dbname=%s user=%s ssl=disable port=5432", wantHost, wantDB, wantUser)
	cases := []struct {
		desc      string
		pgConnect string
	}{
		{
			desc:      "replace host, dbname, user",
			pgConnect: "host=foo dbname=bar user=joe ssl=disable",
		},
		{
			desc:      "replace just some",
			pgConnect: "host=foo dbname=bar ssl=disable",
		},
		{
			desc:      "no replace",
			pgConnect: "ssl=disable",
		},
	}

	for _, c := range cases {
		opts := LoadingOptions{Port: wantPort, Host: wantHost, User: wantUser, PostgresConnect: c.pgConnect}
		cstr := opts.GetConnectString(wantDB)
		if cstr != want {
			t.Errorf("%s: incorrect connect string: got %s want %s", c.desc, cstr, want)
		}
	}
}

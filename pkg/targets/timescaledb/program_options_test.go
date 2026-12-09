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
		{"quoted describe", "statement_cache_mode='describe'",
			"default_query_exec_mode=cache_describe"},
		{"spaces around equals", "statement_cache_mode = describe",
			"default_query_exec_mode=cache_describe"},
		{"quoted and spaces", "statement_cache_mode = 'describe'",
			"default_query_exec_mode=cache_describe"},
		{"prepare", "statement_cache_mode=prepare sslmode=disable",
			"sslmode=disable default_query_exec_mode=cache_statement"},
		{"exec", "statement_cache_mode=exec", "default_query_exec_mode=exec"},
		{"capacity zero", "statement_cache_capacity=0",
			"statement_cache_capacity=0 default_query_exec_mode=describe_exec"},
		{"capacity zero quoted", "statement_cache_capacity = '0'",
			"statement_cache_capacity=0 default_query_exec_mode=describe_exec"},
		{"capacity plus zero", "statement_cache_capacity=+0",
			"statement_cache_capacity=+0 default_query_exec_mode=describe_exec"},
		{"capacity plus zero quoted", "statement_cache_capacity = '+0'",
			"statement_cache_capacity=+0 default_query_exec_mode=describe_exec"},
		{"capacity leading zeros", "statement_cache_capacity=00",
			"statement_cache_capacity=00 default_query_exec_mode=describe_exec"},
		{"capacity negative", "statement_cache_capacity=-1",
			"statement_cache_capacity=-1 default_query_exec_mode=describe_exec"},
		{"capacity plus zero wins over mode",
			"statement_cache_mode=prepare statement_cache_capacity=+0",
			"statement_cache_capacity=+0 default_query_exec_mode=describe_exec"},
		{"capacity nonzero kept", "statement_cache_capacity=100 sslmode=disable",
			"statement_cache_capacity=100 sslmode=disable"},
		{"capacity plus nonzero kept", "statement_cache_capacity=+100 sslmode=disable",
			"statement_cache_capacity=+100 sslmode=disable"},
		{"capacity unparsable left alone", "statement_cache_capacity=1x",
			"statement_cache_capacity=1x"},
		{"capacity kept with mode", "statement_cache_mode=prepare statement_cache_capacity=100",
			"statement_cache_capacity=100 default_query_exec_mode=cache_statement"},
		{"describe capacity migration",
			"statement_cache_mode=describe statement_cache_capacity=100",
			"statement_cache_capacity=100 default_query_exec_mode=cache_describe description_cache_capacity=100"},
		{"describe capacity migration quoted and spaces",
			"statement_cache_mode = 'describe' statement_cache_capacity = '100'",
			"statement_cache_capacity=100 default_query_exec_mode=cache_describe description_cache_capacity=100"},
		{"describe capacity migration canonicalizes plus sign",
			"statement_cache_mode=describe statement_cache_capacity=+100",
			"statement_cache_capacity=+100 default_query_exec_mode=cache_describe description_cache_capacity=100"},
		{"describe capacity migration keeps explicit description capacity",
			"statement_cache_mode=describe statement_cache_capacity=100 description_cache_capacity=50",
			"statement_cache_capacity=100 description_cache_capacity=50 default_query_exec_mode=cache_describe"},
		{"describe without legacy capacity keeps v5 default",
			"statement_cache_mode=describe",
			"default_query_exec_mode=cache_describe"},
		{"describe with disabled capacity stays uncached",
			"statement_cache_mode=describe statement_cache_capacity=0",
			"statement_cache_capacity=0 default_query_exec_mode=describe_exec"},
		{"capacity kept with explicit v5 mode",
			"statement_cache_capacity=0 default_query_exec_mode=describe_exec",
			"statement_cache_capacity=0 default_query_exec_mode=describe_exec"},
		{"explicit v5 option wins", "statement_cache_mode=describe default_query_exec_mode=exec",
			"default_query_exec_mode=exec"},
		{"unknown legacy value dropped", "statement_cache_mode=wat sslmode=disable",
			"sslmode=disable"},
		{"legacy mode in quoted value untouched",
			"application_name='tsbs statement_cache_mode=describe'",
			"application_name='tsbs statement_cache_mode=describe'"},
		{"legacy capacity in quoted value untouched",
			"application_name='tsbs statement_cache_capacity=0' sslmode=disable",
			"application_name='tsbs statement_cache_capacity=0' sslmode=disable"},
		{"escaped quote in value untouched",
			`application_name='it\'s statement_cache_mode=describe' sslmode=disable`,
			`application_name='it\'s statement_cache_mode=describe' sslmode=disable`},
		{"real option after quoted legacy text",
			"application_name='statement_cache_mode=describe' statement_cache_mode=exec",
			"application_name='statement_cache_mode=describe' default_query_exec_mode=exec"},
		{"legacy mode behind unquoted escaped space",
			`application_name=tsbs\ statement_cache_mode=describe`,
			`application_name=tsbs\ statement_cache_mode=describe`},
		{"legacy mode behind unquoted escaped space with real option",
			`application_name=tsbs\ statement_cache_mode=describe sslmode=disable`,
			`application_name=tsbs\ statement_cache_mode=describe sslmode=disable`},
		{"legacy capacity behind unquoted escaped space",
			`application_name=tsbs\ statement_cache_capacity=0`,
			`application_name=tsbs\ statement_cache_capacity=0`},
		{"real option after unquoted escaped legacy text",
			`application_name=tsbs\ statement_cache_mode=describe statement_cache_mode=exec`,
			`application_name=tsbs\ statement_cache_mode=describe default_query_exec_mode=exec`},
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

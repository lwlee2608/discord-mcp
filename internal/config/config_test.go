package config

import (
	"strings"
	"testing"
)

func TestChannelAllowResolve(t *testing.T) {
	ali := User{ID: "111111111111111111", Username: "ali", Name: "Ali B"}
	bob := User{ID: "222222222222222222", Username: "bob", Name: "Bob"}
	two := Config{Users: []User{ali, bob}}
	general := Channel{ID: "800000000000000001", Name: "general", Guild: "Home"}
	aliChannel := Channel{ID: "800000000000000002", Name: "ali", Guild: "Work"}
	mixed := Config{Users: []User{ali}, Channels: []Channel{general, aliChannel}}

	cases := []struct {
		cfg    Config
		target string
		want   string
		err    string
	}{
		{Config{}, "ali", "", "no allowed contacts"},
		{Config{Users: []User{ali}}, "", ali.ID, ""},
		{two, "", "", "target is required"},
		{two, ali.ID, ali.ID, ""},
		{two, "@ALI", ali.ID, ""},
		{two, "ali b", ali.ID, ""},
		{two, "carol", "", "not allowed"},
		{two, "333333333333333333", "", "not allowed"},
		{Config{Users: []User{ali, {ID: "3", Username: "ali2", Name: "ali"}}}, "ali", "", "more than one"},
		{Config{Channels: []Channel{general}}, "", general.ID, ""},
		{mixed, "", "", "target is required"},
		{mixed, "#General", general.ID, ""},
		{mixed, general.ID, general.ID, ""},
		{mixed, "@ali", ali.ID, ""},
		{mixed, "#ali", aliChannel.ID, ""},
		{mixed, "ali", "", "use an id: @ali Ali B (111111111111111111), #ali in Work (800000000000000002)"},
		{mixed, "#random", "", "not allowed"},
	}
	for _, tc := range cases {
		got, err := tc.cfg.Resolve(tc.target)
		if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) || tc.err == "" && (err != nil || got.ID() != tc.want) {
			t.Errorf("Resolve(%q) = %+v, %v", tc.target, got, err)
		}
	}
}

func TestAllowSaveLoad(t *testing.T) {
	dir := t.TempDir()
	var cfg Config
	if !cfg.Add(User{ID: "1", Username: "ali"}) || cfg.Add(User{ID: "1", Username: "ali_new"}) {
		t.Fatal("add reported the wrong result")
	}
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || len(got.Users) != 1 || got.Users[0].Username != "ali_new" {
		t.Fatalf("load = %+v, %v", got, err)
	}
}

package main

import "testing"

func TestNormalizeServerURL(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"192.168.1.10:9090", "http://192.168.1.10:9090", true},
		{"http://host:9090/", "http://host:9090", true},
		{"https://example.com", "https://example.com", true},
		{"", "", false},
		{"ftp://host", "", false},
		{"http://host/path", "", false},
	}
	for _, c := range cases {
		got, err := normalizeServerURL(c.in)
		if c.ok && (err != nil || got != c.want) {
			t.Errorf("normalize(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
		if !c.ok && err == nil {
			t.Errorf("normalize(%q) unexpectedly succeeded: %q", c.in, got)
		}
	}
}

func TestClientStringsComplete(t *testing.T) {
	for key, tr := range clientMessages {
		for _, lang := range []string{langEN, langZHCN, langZHTW} {
			if tr[lang] == "" {
				t.Errorf("%s missing %s", key, lang)
			}
		}
	}
}

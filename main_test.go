package main

import "testing"

func TestParseTestNames(t *testing.T) {
	got := parseTestNames("TestAlpha\nTestBeta\nBenchmarkThing\nExampleThing\nok example.com/p [no tests to run]\nTestAlpha\n")
	if len(got) != 2 || got[0] != "TestAlpha" || got[1] != "TestBeta" {
		t.Fatalf("unexpected tests: %#v", got)
	}
}

func TestSanitize(t *testing.T) {
	if got := sanitize(`example.com/a:b\\c`); got != "example.com_a_b__c" {
		t.Fatalf("sanitize = %q", got)
	}
	if got := sanitize("..."); got != "item" {
		t.Fatalf("empty sanitize = %q", got)
	}
}

func TestCygwinPathToWindows(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{"/cygdrive/d/github", "d:\\github", true},
		{"/cygdrive/C/work/project", "C:\\work\\project", true},
		{"/cygdrive/d", "d:\\", true},
		{"/cygdrive/d/", "d:\\", true},
		{"/cygdrive/dx/path", "/cygdrive/dx/path", false},
		{"/cygdrive/1/path", "/cygdrive/1/path", false},
		{"/tmp/project", "/tmp/project", false},
	}
	for _, tt := range tests {
		got, ok := cygwinPathToWindows(tt.input)
		if got != tt.want || ok != tt.ok {
			t.Errorf("cygwinPathToWindows(%q) = (%q, %v), want (%q, %v)", tt.input, got, ok, tt.want, tt.ok)
		}
	}
}

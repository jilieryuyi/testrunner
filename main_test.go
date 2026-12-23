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

package main

import "testing"

func TestTailLogString(t *testing.T) {
	if got := tailLogString("", 10); got != "" {
		t.Fatalf("expected empty output, got %q", got)
	}
	got := tailLogString("l1\nl2\nl3\nl4\n", 2)
	if got != "l3\nl4" {
		t.Fatalf("expected %q, got %q", "l3\nl4", got)
	}
}

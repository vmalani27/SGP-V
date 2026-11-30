package daemon

import "testing"

func TestTailLogString(t *testing.T) {
	if got := TailLogString("", 10); got != "" {
		t.Fatalf("expected empty output, got %q", got)
	}
	got := TailLogString("l1\nl2\nl3\nl4\n", 2)
	if got != "l3\nl4" {
		t.Fatalf("expected %q, got %q", "l3\nl4", got)
	}
}

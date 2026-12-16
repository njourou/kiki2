package mpesa

import "testing"

func TestMessagesForAmount(t *testing.T) {
	if MessagesForAmount(50) != 0 {
		t.Fatal("below min should be 0")
	}
	if got := MessagesForAmount(100); got != 50 {
		t.Fatalf("KSh 100 => 50, got %d", got)
	}
	if got := MessagesForAmount(200); got != 100 {
		t.Fatalf("KSh 200 => 100, got %d", got)
	}
	if TokensForAmount(100) != 50 {
		t.Fatal("TokensForAmount alias mismatch")
	}
}

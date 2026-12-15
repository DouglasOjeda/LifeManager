package config

import "testing"

func TestCIBreaker(t *testing.T) {
	t.Fatal("deliberate failure to prove CI catches failing Go tests")
}

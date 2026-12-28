package server

import "testing"

// TestDeliberateCIFailure exists only to verify that CI reports red on a
// failing test for P0-T06; it is removed in the follow-up commit.
func TestDeliberateCIFailure(t *testing.T) {
	t.Fatal("deliberate failure to verify CI goes red (P0-T06)")
}

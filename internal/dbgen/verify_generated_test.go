package dbgen_test

import (
	"testing"

	"outboxer/internal/dbgen"
)

// TestGeneratedTypes verifies that sqlc generated the expected types
func TestGeneratedTypes(t *testing.T) {
	// Verify User struct exists and has expected fields
	var user dbgen.User
	_ = user.ID
	_ = user.Username
	_ = user.CreatedAt

	// Verify Outbox struct exists and has expected fields
	var outbox dbgen.Outbox
	_ = outbox.ID
	_ = outbox.Name
	_ = outbox.Payload
	_ = outbox.ReservedUntil
	_ = outbox.Retries
	_ = outbox.CreatedAt

	t.Log("All generated types have expected fields")
}

// TestQuerierInterface verifies the Querier interface was generated
func TestQuerierInterface(t *testing.T) {
	// This test verifies that the Querier interface exists
	// by attempting to assign nil to a variable of that type
	var _ dbgen.Querier = (*dbgen.Queries)(nil)

	t.Log("Querier interface exists and Queries implements it")
}

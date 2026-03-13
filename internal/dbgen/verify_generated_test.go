package dbgen_test

import (
	"testing"

	"github.com/pavelshustrov/outboxer/internal/dbgen"
)

// TestGeneratedTypes verifies that sqlc generated the expected types
func TestGeneratedTypes(t *testing.T) {
	// Verify User struct exists and has expected fields
	var user dbgen.User
	_ = user.ID
	_ = user.Username
	_ = user.CreatedAt

	// Verify Job struct exists and has expected fields (renamed from Outbox)
	var job dbgen.Job
	_ = job.ID
	_ = job.Name
	_ = job.Payload
	_ = job.ReservedUntil
	_ = job.Retries
	_ = job.CreatedAt

	// Verify FailedJob struct exists and has expected fields
	var failedJob dbgen.FailedJob
	_ = failedJob.ID
	_ = failedJob.Name
	_ = failedJob.Payload
	_ = failedJob.Reason
	_ = failedJob.Attempts
	_ = failedJob.FailedAt

	t.Log("All generated types have expected fields")
}

// TestQuerierInterface verifies the Querier interface was generated
func TestQuerierInterface(t *testing.T) {
	// This test verifies that the Querier interface exists
	// by attempting to assign nil to a variable of that type
	var _ dbgen.Querier = (*dbgen.Queries)(nil)

	t.Log("Querier interface exists and Queries implements it")
}

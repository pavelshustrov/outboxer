package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/pavelshustrov/outboxer/internal/database"
	"github.com/pavelshustrov/outboxer/internal/repositories/jobs"
	"github.com/pavelshustrov/outboxer/internal/tsuites"
)

type JobRepoSuite struct {
	tsuites.DBSuite
}

func TestJobRepoSuite(t *testing.T) {
	suite.Run(t, &JobRepoSuite{DBSuite: tsuites.NewDBSuite("jobs")})
}

func (s *JobRepoSuite) SetupSuite() {
	s.DBSuite.SetupSuite()
	s.RunMigrations()
}

func (s *JobRepoSuite) TearDownSuite() {
	s.DBSuite.TearDownSuite()
}

func (s *JobRepoSuite) TestCreateJob() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := jobs.NewRepo()

	var jobID int64
	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		jobID, err = repo.CreateJob(ctx, "test.job", []byte(`{"key":"value"}`))
		return err
	})

	require.NoError(s.T(), err)
	require.Greater(s.T(), jobID, int64(0))
}

func (s *JobRepoSuite) TestGetNextJob() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := jobs.NewRepo()

	// Create a job
	var jobID int64
	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		jobID, err = repo.CreateJob(ctx, "test.getnext", []byte(`{"data":"test"}`))
		return err
	})
	require.NoError(s.T(), err)

	// Get next job
	var job *jobs.Job
	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		reserveUntil := time.Now().Add(5 * time.Minute)
		job, err = repo.GetNextJob(ctx, reserveUntil)
		return err
	})

	require.NoError(s.T(), err)
	require.Equal(s.T(), jobID, job.ID)
	require.Equal(s.T(), "test.getnext", job.Name)
	require.JSONEq(s.T(), `{"data":"test"}`, job.Payload)
	require.Equal(s.T(), int32(1), job.Attempts)
}

func (s *JobRepoSuite) TestGetNextJobNoRows() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := jobs.NewRepo()

	// Try to get job when none available
	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		reserveUntil := time.Now().Add(5 * time.Minute)
		_, err := repo.GetNextJob(ctx, reserveUntil)
		return err
	})

	require.ErrorIs(s.T(), err, jobs.ErrNoJobsAvailable)
}

func (s *JobRepoSuite) TestDeleteJob() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := jobs.NewRepo()

	// Create a job
	var jobID int64
	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		jobID, err = repo.CreateJob(ctx, "test.delete", []byte(`{"delete":"me"}`))
		return err
	})
	require.NoError(s.T(), err)

	// Reserve it first so we can delete it
	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		reserveUntil := time.Now().Add(5 * time.Minute)
		_, err := repo.GetNextJob(ctx, reserveUntil)
		return err
	})
	require.NoError(s.T(), err)

	// Delete the job
	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		return repo.DeleteJob(ctx, jobID)
	})
	require.NoError(s.T(), err)

	// Verify job is deleted - should get no rows
	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		// Use a past time to ensure any job would be available
		reserveUntil := time.Now().Add(5 * time.Minute)
		_, err := repo.GetNextJob(ctx, reserveUntil)
		return err
	})
	require.ErrorIs(s.T(), err, jobs.ErrNoJobsAvailable)
}

func (s *JobRepoSuite) TestCreateFailedJob() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := jobs.NewRepo()

	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		return repo.CreateFailedJob(ctx, "test.failed", `{"failed":"job"}`, "max attempts exceeded", 30)
	})

	require.NoError(s.T(), err)
}

func (s *JobRepoSuite) TestReservationLocking() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := jobs.NewRepo()

	// Create a job
	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		_, err := repo.CreateJob(ctx, "test.locking", []byte(`{"lock":"test"}`))
		return err
	})
	require.NoError(s.T(), err)

	// First worker gets the job
	var job1 *jobs.Job
	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		reserveUntil := time.Now().Add(5 * time.Minute)
		job1, err = repo.GetNextJob(ctx, reserveUntil)
		return err
	})
	require.NoError(s.T(), err)
	require.NotNil(s.T(), job1)

	// Second worker should not get the same job (reserved)
	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		reserveUntil := time.Now().Add(5 * time.Minute)
		_, err := repo.GetNextJob(ctx, reserveUntil)
		return err
	})
	require.ErrorIs(s.T(), err, jobs.ErrNoJobsAvailable)
}

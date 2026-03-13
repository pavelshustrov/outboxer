package users_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/pavelshustrov/outboxer/internal/database"
	"github.com/pavelshustrov/outboxer/internal/repositories/users"
	"github.com/pavelshustrov/outboxer/internal/tsuites"
)

type UserRepoSuite struct {
	tsuites.DBSuite
}

func TestUserRepoSuite(t *testing.T) {
	suite.Run(t, &UserRepoSuite{DBSuite: tsuites.NewDBSuite("users")})
}

func (s *UserRepoSuite) SetupSuite() {
	s.DBSuite.SetupSuite()
	s.RunMigrations()
}

func (s *UserRepoSuite) TearDownSuite() {
	s.DBSuite.TearDownSuite()
}

func (s *UserRepoSuite) TestCreateUser() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := users.NewRepo()

	var userID int64
	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		userID, err = repo.Create(ctx, "testuser")
		return err
	})

	require.NoError(s.T(), err)
	require.Greater(s.T(), userID, int64(0))
}

func (s *UserRepoSuite) TestGetUserByID() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := users.NewRepo()

	var userID int64
	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		userID, err = repo.Create(ctx, "getbyid_user")
		return err
	})
	require.NoError(s.T(), err)

	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		user, err := repo.GetByID(ctx, userID)
		if err != nil {
			return err
		}
		require.Equal(s.T(), "getbyid_user", user.Username)
		return nil
	})
	require.NoError(s.T(), err)
}

func (s *UserRepoSuite) TestGetUserByUsername() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := users.NewRepo()

	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		_, err := repo.Create(ctx, "alice")
		return err
	})
	require.NoError(s.T(), err)

	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		user, err := repo.GetByUsername(ctx, "alice")
		if err != nil {
			return err
		}
		require.Equal(s.T(), "alice", user.Username)
		require.Greater(s.T(), user.ID, int64(0))
		return nil
	})
	require.NoError(s.T(), err)
}

func (s *UserRepoSuite) TestCreateUserDuplicate() {
	ctx := context.Background()
	transactor := database.NewTransactor(s.DBPool)
	repo := users.NewRepo()

	// Create first user
	err := transactor.RunInTx(ctx, func(ctx context.Context) error {
		_, err := repo.Create(ctx, "duplicate_user")
		return err
	})
	require.NoError(s.T(), err)

	// Try to create duplicate - should fail
	err = transactor.RunInTx(ctx, func(ctx context.Context) error {
		_, err := repo.Create(ctx, "duplicate_user")
		return err
	})
	require.Error(s.T(), err)
}

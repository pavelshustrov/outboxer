package tsuites

import (
	"context"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

type DBSuite struct {
	suite.Suite
	PostgresContainer *postgres.PostgresContainer

	Prefix string
	DBPool *pgxpool.Pool
}

func NewDBSuite(prefix string) DBSuite {
	return DBSuite{
		Prefix: prefix,
	}
}

func (suite *DBSuite) SetupSuite() {
	var err error
	ctx := context.TODO()
	suite.PostgresContainer, err = postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase(fmt.Sprintf("%s_%s", suite.Prefix, uuid.New().String())),
		postgres.WithUsername(uuid.New().String()),
		postgres.WithPassword(uuid.New().String()),
		postgres.BasicWaitStrategies(),
	)
	require.NoError(suite.T(), err)

	suite.DBPool, err = pgxpool.New(context.TODO(), suite.PGConnString())
	require.NoError(suite.T(), err)
}

func (suite *DBSuite) TearDownSuite() {
	suite.DBPool.Close()

	require.NoError(suite.T(), testcontainers.TerminateContainer(suite.PostgresContainer))
}

func (suite *DBSuite) PGConnString() string {
	connectionString, err := suite.PostgresContainer.ConnectionString(context.TODO(), "sslmode=disable")
	require.NoError(suite.T(), err)

	return connectionString
}

const DefaultMigrationsPath = "file://../../../db/migrations"

// RunMigrations runs all migrations from the default path (migrations/)
func (suite *DBSuite) RunMigrations() {
	suite.RunMigrationsFrom(DefaultMigrationsPath)
}

// RunMigrationsFrom runs all migrations from a custom path
func (suite *DBSuite) RunMigrationsFrom(migrationsPath string) {
	m, err := migrate.New(migrationsPath, suite.PGConnString())
	require.NoError(suite.T(), err)
	defer m.Close()

	err = m.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		require.NoError(suite.T(), err)
	}
}

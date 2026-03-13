package database_test

import (
	"context"
	"github.com/pavelshustrov/outboxer/internal/tsuites"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"testing"
)

type TransactorSuite struct {
	tsuites.DBSuite
	ctx context.Context
}

func TestStoreSuite(t *testing.T) {
	suite.Run(t, &TransactorSuite{DBSuite: tsuites.NewDBSuite("transactor")})
}

func (suite *TransactorSuite) SetupSuite() {
	suite.DBSuite.SetupSuite()
}

func (suite *TransactorSuite) TearDownSuite() {
	suite.DBSuite.TearDownSuite()
}

func (suite *TransactorSuite) TestPositiveScenario() {
	_, err := suite.DBPool.Exec(context.TODO(), "select 1")
	require.NoError(suite.T(), err)
}

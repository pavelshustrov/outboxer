package e2e_test

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/pavelshustrov/outboxer/internal/database"
	"github.com/pavelshustrov/outboxer/internal/e2e"
	"github.com/pavelshustrov/outboxer/internal/repositories/jobs"
	"github.com/pavelshustrov/outboxer/internal/repositories/users"
	userservice "github.com/pavelshustrov/outboxer/internal/services/users"
)

var _ = Describe("Creating a user", func() {
	var (
		pool        *pgxpool.Pool
		cleanup     func()
		userService *userservice.Service
		transactor  *database.Transactor
	)

	BeforeEach(func() {
		pool, cleanup = e2e.SetupTestDB()
		transactor = database.NewTransactor(pool)
		userRepo := users.NewRepo()
		jobRepo := jobs.NewRepo()
		userService = userservice.NewService(userRepo, jobRepo, transactor)
	})

	AfterEach(func() {
		cleanup()
	})

	Context("with a valid username", func() {
		It("inserts a user row in the database", func() {
			ctx := context.Background()
			result, err := userService.CreateUser(ctx, "alice")
			Expect(err).NotTo(HaveOccurred())
			Expect(result.UserID).To(BeNumerically(">", 0))
			Expect(result.Username).To(Equal("alice"))

			var username string
			err = pool.QueryRow(ctx, "SELECT username FROM users WHERE id = $1", result.UserID).Scan(&username)
			Expect(err).NotTo(HaveOccurred())
			Expect(username).To(Equal("alice"))
		})

		It("creates an outbox event with name 'user_created'", func() {
			ctx := context.Background()
			_, err := userService.CreateUser(ctx, "bob")
			Expect(err).NotTo(HaveOccurred())

			var name string
			err = pool.QueryRow(ctx, "SELECT name FROM outbox ORDER BY id DESC LIMIT 1").Scan(&name)
			Expect(err).NotTo(HaveOccurred())
			Expect(name).To(Equal("user_created"))
		})

		It("outbox payload contains the correct user_id and username", func() {
			ctx := context.Background()
			result, err := userService.CreateUser(ctx, "charlie")
			Expect(err).NotTo(HaveOccurred())

			var payloadBytes []byte
			err = pool.QueryRow(ctx, "SELECT payload FROM outbox ORDER BY id DESC LIMIT 1").Scan(&payloadBytes)
			Expect(err).NotTo(HaveOccurred())

			var payload map[string]interface{}
			Expect(json.Unmarshal(payloadBytes, &payload)).To(Succeed())
			Expect(payload["user_id"]).To(BeEquivalentTo(result.UserID))
			Expect(payload["username"]).To(Equal("charlie"))
		})

		It("both user and outbox rows are committed atomically", func() {
			ctx := context.Background()
			result, err := userService.CreateUser(ctx, "dave")
			Expect(err).NotTo(HaveOccurred())

			var userCount int
			err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM users WHERE id = $1", result.UserID).Scan(&userCount)
			Expect(err).NotTo(HaveOccurred())
			Expect(userCount).To(Equal(1))

			var outboxCount int
			err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox WHERE name = 'user_created'").Scan(&outboxCount)
			Expect(err).NotTo(HaveOccurred())
			Expect(outboxCount).To(BeNumerically(">=", 1))
		})
	})

	Context("with a duplicate username", func() {
		BeforeEach(func() {
			ctx := context.Background()
			_, err := userService.CreateUser(ctx, "existing_user")
			Expect(err).NotTo(HaveOccurred())
		})

		It("returns an error indicating username conflict", func() {
			ctx := context.Background()
			_, err := userService.CreateUser(ctx, "existing_user")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("username already taken"))
		})

		It("does not create an outbox event for the failed attempt", func() {
			ctx := context.Background()

			var countBefore int
			err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&countBefore)
			Expect(err).NotTo(HaveOccurred())

			_, err = userService.CreateUser(ctx, "existing_user")
			Expect(err).To(HaveOccurred())

			var countAfter int
			err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&countAfter)
			Expect(err).NotTo(HaveOccurred())
			Expect(countAfter).To(Equal(countBefore))
		})

		It("does not create a duplicate user row", func() {
			ctx := context.Background()

			_, err := userService.CreateUser(ctx, "existing_user")
			Expect(err).To(HaveOccurred())

			var count int
			err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM users WHERE username = 'existing_user'").Scan(&count)
			Expect(err).NotTo(HaveOccurred())
			Expect(count).To(Equal(1))
		})
	})
})

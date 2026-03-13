package e2e_test

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/pavelshustrov/outboxer/internal/database"
	"github.com/pavelshustrov/outboxer/internal/e2e"
	"github.com/pavelshustrov/outboxer/internal/repositories/jobs"
	"github.com/pavelshustrov/outboxer/internal/repositories/users"
	"github.com/pavelshustrov/outboxer/internal/services/outbox"
	"github.com/pavelshustrov/outboxer/internal/services/outbox/jobs/user_created"
	userservice "github.com/pavelshustrov/outboxer/internal/services/users"
)

var _ = Describe("End-to-end user creation and event processing", func() {
	var (
		pool    *pgxpool.Pool
		cleanup func()
	)

	BeforeEach(func() {
		pool, cleanup = e2e.SetupTestDB()
	})

	AfterEach(func() {
		cleanup()
	})

	It("creates a user, outbox worker processes the event, outbox is empty after", func() {
		ctx := context.Background()

		// Wire real services
		transactor := database.NewTransactor(pool)
		userRepo := users.NewRepo()
		jobRepo := jobs.NewRepo()
		userService := userservice.NewService(userRepo, jobRepo, transactor)

		// Step 1: Create a user
		result, err := userService.CreateUser(ctx, "alice")
		Expect(err).NotTo(HaveOccurred())
		Expect(result.UserID).To(BeNumerically(">", 0))

		// Step 2: Verify user row exists
		var username string
		err = pool.QueryRow(ctx, "SELECT username FROM users WHERE id = $1", result.UserID).Scan(&username)
		Expect(err).NotTo(HaveOccurred())
		Expect(username).To(Equal("alice"))

		// Step 3: Verify outbox row exists with correct payload
		var outboxPayload []byte
		var outboxName string
		err = pool.QueryRow(ctx, "SELECT name, payload FROM outbox ORDER BY id DESC LIMIT 1").Scan(&outboxName, &outboxPayload)
		Expect(err).NotTo(HaveOccurred())
		Expect(outboxName).To(Equal("user_created"))

		var payload map[string]interface{}
		Expect(json.Unmarshal(outboxPayload, &payload)).To(Succeed())
		Expect(payload["user_id"]).To(BeEquivalentTo(result.UserID))
		Expect(payload["username"]).To(Equal("alice"))

		// Step 4: Start outbox worker
		outboxService, err := outbox.NewService(outbox.Options{
			Workers:    1,
			IdleTime:   100 * time.Millisecond,
			ReserveFor: 30 * time.Second,
			JobRepo:    jobRepo,
			Transactor: transactor,
		})
		Expect(err).NotTo(HaveOccurred())
		outboxService.MustRegisterJob(user_created.New())

		workerCtx, workerCancel := context.WithCancel(ctx)
		defer workerCancel()

		go func() {
			_ = outboxService.Run(workerCtx)
		}()

		// Step 5: Eventually the outbox table is empty
		Eventually(func() int {
			var count int
			err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count)
			if err != nil {
				return -1
			}
			return count
		}, 5*time.Second, 100*time.Millisecond).Should(Equal(0))

		// Step 6: Verify no failed_jobs
		var failedCount int
		err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM failed_jobs").Scan(&failedCount)
		Expect(err).NotTo(HaveOccurred())
		Expect(failedCount).To(Equal(0))

		// Step 7: User still exists (not affected by job processing)
		err = pool.QueryRow(ctx, "SELECT username FROM users WHERE id = $1", result.UserID).Scan(&username)
		Expect(err).NotTo(HaveOccurred())
		Expect(username).To(Equal("alice"))

		workerCancel()
	})
})

package e2e_test

import (
	"context"
	"encoding/json"
	"fmt"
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

var _ = Describe("Processing outbox events", func() {
	var (
		pool       *pgxpool.Pool
		cleanup    func()
		transactor *database.Transactor
		jobRepo    *jobs.Repo
	)

	BeforeEach(func() {
		pool, cleanup = e2e.SetupTestDB()
		transactor = database.NewTransactor(pool)
		jobRepo = jobs.NewRepo()
	})

	AfterEach(func() {
		cleanup()
	})

	Context("when a user_created job exists", func() {
		BeforeEach(func() {
			ctx := context.Background()
			userRepo := users.NewRepo()
			svc := userservice.NewService(userRepo, jobRepo, transactor)
			_, err := svc.CreateUser(ctx, "worker_test_user")
			Expect(err).NotTo(HaveOccurred())
		})

		It("the worker picks it up and deletes it from the outbox", func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			outboxService, err := outbox.NewService(outbox.Options{
				Workers:    1,
				IdleTime:   100 * time.Millisecond,
				ReserveFor: 30 * time.Second,
				JobRepo:    jobRepo,
				Transactor: transactor,
			})
			Expect(err).NotTo(HaveOccurred())
			outboxService.MustRegisterJob(user_created.New())

			go func() {
				_ = outboxService.Run(ctx)
			}()

			Eventually(func() int {
				var count int
				err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count)
				if err != nil {
					return -1
				}
				return count
			}, 5*time.Second, 100*time.Millisecond).Should(Equal(0))

			cancel()
		})

		It("no failed_jobs entry is created", func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			outboxService, err := outbox.NewService(outbox.Options{
				Workers:    1,
				IdleTime:   100 * time.Millisecond,
				ReserveFor: 30 * time.Second,
				JobRepo:    jobRepo,
				Transactor: transactor,
			})
			Expect(err).NotTo(HaveOccurred())
			outboxService.MustRegisterJob(user_created.New())

			go func() {
				_ = outboxService.Run(ctx)
			}()

			Eventually(func() int {
				var count int
				err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count)
				if err != nil {
					return -1
				}
				return count
			}, 5*time.Second, 100*time.Millisecond).Should(Equal(0))

			var failedCount int
			err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM failed_jobs").Scan(&failedCount)
			Expect(err).NotTo(HaveOccurred())
			Expect(failedCount).To(Equal(0))

			cancel()
		})
	})

	Context("when a job has no registered handler", func() {
		BeforeEach(func() {
			ctx := context.Background()
			payload, _ := json.Marshal(map[string]string{"key": "value"})
			err := transactor.RunInTx(ctx, func(txCtx context.Context) error {
				_, err := jobRepo.CreateJob(txCtx, "unregistered_job", payload)
				return err
			})
			Expect(err).NotTo(HaveOccurred())
		})

		It("moves the job to failed_jobs and deletes it from the outbox", func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			outboxService, err := outbox.NewService(outbox.Options{
				Workers:    1,
				IdleTime:   100 * time.Millisecond,
				ReserveFor: 30 * time.Second,
				JobRepo:    jobRepo,
				Transactor: transactor,
			})
			Expect(err).NotTo(HaveOccurred())
			// No handlers registered

			go func() {
				_ = outboxService.Run(ctx)
			}()

			Eventually(func() int {
				var count int
				err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count)
				if err != nil {
					return -1
				}
				return count
			}, 5*time.Second, 100*time.Millisecond).Should(Equal(0))

			var failedCount int
			err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM failed_jobs").Scan(&failedCount)
			Expect(err).NotTo(HaveOccurred())
			Expect(failedCount).To(Equal(1))

			var reason string
			err = pool.QueryRow(ctx, "SELECT reason FROM failed_jobs WHERE name = 'unregistered_job'").Scan(&reason)
			Expect(err).NotTo(HaveOccurred())
			Expect(reason).To(Equal("no handler registered"))

			cancel()
		})
	})

	Context("when a job exceeds max attempts", func() {
		It("moves it to failed_jobs with the error reason", func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			// Insert a job with retries already at max-1 so next failure triggers move
			_, err := pool.Exec(ctx,
				"INSERT INTO outbox (name, payload, reserved_until, retries) VALUES ($1, $2, NOW(), $3)",
				"failing_job",
				[]byte(`{"test": true}`),
				1, // will be attempt 1, and our handler has MaxAttempts=1
			)
			Expect(err).NotTo(HaveOccurred())

			// Create a job handler that always fails with MaxAttempts=1
			failingJob := &failingJobHandler{}

			outboxService, err := outbox.NewService(outbox.Options{
				Workers:    1,
				IdleTime:   100 * time.Millisecond,
				ReserveFor: 30 * time.Second,
				JobRepo:    jobRepo,
				Transactor: transactor,
			})
			Expect(err).NotTo(HaveOccurred())
			outboxService.MustRegisterJob(failingJob)

			go func() {
				_ = outboxService.Run(ctx)
			}()

			Eventually(func() int {
				var count int
				err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM failed_jobs WHERE name = 'failing_job'").Scan(&count)
				if err != nil {
					return 0
				}
				return count
			}, 5*time.Second, 100*time.Millisecond).Should(Equal(1))

			var reason string
			err = pool.QueryRow(ctx, "SELECT reason FROM failed_jobs WHERE name = 'failing_job'").Scan(&reason)
			Expect(err).NotTo(HaveOccurred())
			Expect(reason).To(Equal("intentional failure"))

			cancel()
		})
	})
})

// failingJobHandler is a job handler that always fails.
type failingJobHandler struct {
	outbox.DefaultJob
}

func (j *failingJobHandler) Name() string { return "failing_job" }

func (j *failingJobHandler) Handle(_ context.Context, _ string) error {
	return fmt.Errorf("intentional failure")
}

func (j *failingJobHandler) MaxAttempts() int { return 1 }

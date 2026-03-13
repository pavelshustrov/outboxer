package jobs

import (
	"fmt"

	"github.com/pavelshustrov/outboxer/internal/services/outbox"
)

// Registry maintains a mapping of job names to job handlers.
// It provides centralized job management and validation.
type Registry struct {
	jobs map[string]outbox.Job
}

// NewRegistry creates a new job registry.
func NewRegistry() *Registry {
	return &Registry{
		jobs: make(map[string]outbox.Job),
	}
}

// Register adds a job to the registry with validation.
// Returns an error if the job is nil, has an empty name, or if a job
// with the same name is already registered.
func (r *Registry) Register(job outbox.Job) error {
	if job == nil {
		return fmt.Errorf("cannot register nil job")
	}

	name := job.Name()
	if name == "" {
		return fmt.Errorf("job name cannot be empty")
	}

	if _, exists := r.jobs[name]; exists {
		return fmt.Errorf("job with name %q is already registered", name)
	}

	r.jobs[name] = job
	return nil
}

// MustRegister adds a job to the registry and panics on error.
// Use this during application startup when registration failures should be fatal.
func (r *Registry) MustRegister(job outbox.Job) {
	if err := r.Register(job); err != nil {
		panic(err)
	}
}

// GetAll returns all registered jobs.
// Useful for batch registration with the outbox service.
func (r *Registry) GetAll() []outbox.Job {
	jobs := make([]outbox.Job, 0, len(r.jobs))
	for _, job := range r.jobs {
		jobs = append(jobs, job)
	}
	return jobs
}

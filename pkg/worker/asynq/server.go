package asynq

import (
	"runtime"

	"github.com/hibiken/asynq"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/pkg/worker"
)

// ServerOption configures the worker server during NewServer. An option that returns an error
// aborts construction.
type ServerOption func(s *server) error

// UniquenessTimeout defines the maximum duration, in hours, for which a unique job remains locked
// in the queue. If the job does not complete within this timeout, the lock is released, allowing
// a new instance of the job to be enqueued and executed.
func UniquenessTimeout(timeout int) ServerOption {
	return func(s *server) error {
		s.uniquenessTimeout = timeout

		return nil
	}
}

type server struct {
	redisURI          string
	asynqSrv          *asynq.Server
	asynqMux          *asynq.ServeMux
	asynqSch          *asynq.Scheduler
	uniquenessTimeout int

	queues    queues
	tasks     []worker.Task
	cronjobs  []worker.Cronjob
	cronNames map[string]string
}

// NewServer builds a worker server backed by asynq. Tasks and cron jobs are registered on the
// returned server; nothing runs until Start.
func NewServer(redisURI string, opts ...ServerOption) worker.Server {
	s := &server{
		redisURI: redisURI,
		queues:   queues{cronQueue: 1},
		tasks:    []worker.Task{},
		cronjobs: []worker.Cronjob{},
	}

	for _, opt := range opts {
		if err := opt(s); err != nil {
			return nil // NOTE: currently all opts returns nil
		}
	}

	return s
}

func (s *server) HandleTask(pattern worker.TaskPattern, handler worker.TaskHandler, opts ...worker.TaskOption) {
	pattern.MustValidate()

	if _, ok := s.queues[pattern.Queue()]; !ok {
		s.queues[pattern.Queue()] = 1
	}

	task := worker.Task{Pattern: pattern, Handler: handler}
	for _, opt := range opts {
		opt(&task)
	}

	s.tasks = append(s.tasks, task)
}

func (s *server) HandleCron(name string, spec worker.CronSpec, handler worker.CronHandler, opts ...worker.CronjobOption) {
	spec.MustValidate()
	if name == "" {
		panic("cron job name must not be empty")
	}

	cronjob := worker.Cronjob{
		Identifier: uuid.Generate(),
		Name:       name,
		Spec:       spec,
		Handler:    handler,
	}

	for _, opt := range opts {
		opt(&cronjob)
	}

	s.cronjobs = append(s.cronjobs, cronjob)
}

func (s *server) Start() error {
	if err := s.setupAsynq(); err != nil {
		return err
	}

	if err := s.asynqSrv.Start(s.asynqMux); err != nil {
		return worker.ErrServerStartFailed
	}

	if err := s.asynqSch.Start(); err != nil {
		return worker.ErrServerStartFailed
	}

	return nil
}

func (s *server) Shutdown() {
	s.asynqSrv.Shutdown()
	s.asynqSch.Shutdown()
}

func (s *server) setupAsynq() error {
	addr, err := asynq.ParseRedisURI(s.redisURI)
	if err != nil {
		return err
	}

	s.asynqSch = asynq.NewScheduler(addr, nil)
	s.asynqMux = asynq.NewServeMux()
	s.asynqSrv = asynq.NewServer(
		addr,
		asynq.Config{ //nolint:exhaustruct
			Concurrency:  runtime.NumCPU(),
			Queues:       s.queues,
			ErrorHandler: asynq.ErrorHandlerFunc(s.logTaskFailure),
		},
	)

	for _, t := range s.tasks {
		s.asynqMux.HandleFunc(t.Pattern.String(), taskToAsynq(t.Handler))
	}

	s.cronNames = make(map[string]string, len(s.cronjobs))
	for _, c := range s.cronjobs {
		s.cronNames[c.Identifier] = c.Name
		s.asynqMux.HandleFunc(c.Identifier, cronToAsynq(c.Handler))
		task := asynq.NewTask(c.Identifier, nil, asynq.Queue(cronQueue))
		if _, err := s.asynqSch.Register(c.Spec.String(), task, buildCronOptions(s, &c)...); err != nil {
			return worker.ErrHandleCronFailed
		}
	}

	return nil
}

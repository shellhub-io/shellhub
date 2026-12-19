package worker

// Server represents a process that handles tasks and cronjobs. A [Client] can submit
// tasks.
type Server interface {
	// HandleTask registers a handler for each payload that matches the pattern.
	// It panics if the pattern is invalid.
	HandleTask(pattern TaskPattern, cb TaskHandler, opts ...TaskOption)
	// HandleCron executes the cronFunc every time the cron specification is met. The name
	// identifies the job in logs, such as when a run fails.
	//
	// It panics if the cron specification is invalid or the name is empty.
	HandleCron(name string, spec CronSpec, cronFunc CronHandler, opts ...CronjobOption)
	// Start returns without waiting for tasks to finish. It returns the Redis configuration
	// error, [ErrHandleCronFailed] if scheduling fails, or [ErrServerStartFailed] if the
	// worker or scheduler fails to start.
	Start() error
	// Shutdown waits for active tasks and requeues those that exceed the shutdown timeout.
	Shutdown()
}

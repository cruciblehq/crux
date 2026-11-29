package agent

// State of one worker process on the instance.
type WorkerStatus struct {
	Name     string  `codec:"name"`     // Name of the worker.
	Image    ImageID `codec:"image"`    // Image the worker runs.
	Running  bool    `codec:"running"`  // Whether the worker's main process is running.
	Restarts int     `codec:"restarts"` // Times the agent restarted the worker since the blueprint started.
}

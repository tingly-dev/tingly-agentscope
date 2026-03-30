package subagent

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// PoolWrapper wraps a worker pool for concurrent task execution
type PoolWrapper struct {
	workers    int
	taskQueue  chan func()
	wg         sync.WaitGroup
	once       sync.Once
	shutdownCh chan struct{}
	mu         sync.Mutex
	running    bool
}

// NewPoolWrapper creates a new pool wrapper with specified number of workers
func NewPoolWrapper(workers int) *PoolWrapper {
	return &PoolWrapper{
		workers:    workers,
		taskQueue:  make(chan func(), 100),
		shutdownCh: make(chan struct{}),
	}
}

// Start initializes the worker pool
func (p *PoolWrapper) Start() {
	p.once.Do(func() {
		p.mu.Lock()
		p.running = true
		p.mu.Unlock()

		for i := 0; i < p.workers; i++ {
			p.wg.Add(1)
			go p.worker(i)
		}
	})
}

// worker processes tasks from the queue
func (p *PoolWrapper) worker(id int) {
	defer p.wg.Done()

	for {
		select {
		case task := <-p.taskQueue:
			if task != nil {
				task()
			}
		case <-p.shutdownCh:
			return
		}
	}
}

// Submit adds a task to the queue
func (p *PoolWrapper) Submit(task func()) error {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return fmt.Errorf("pool is not running")
	}
	p.mu.Unlock()

	select {
	case p.taskQueue <- task:
		return nil
	case <-p.shutdownCh:
		return fmt.Errorf("pool is shutting down")
	default:
		return fmt.Errorf("task queue is full")
	}
}

// Stop gracefully shuts down the pool
func (p *PoolWrapper) Stop() {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return
	}
	p.running = false
	p.mu.Unlock()

	close(p.shutdownCh)
	p.wg.Wait()
}

// IsRunning returns true if the pool is running
func (p *PoolWrapper) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// ExecutorConfig holds configuration for SubagentExecutor
type ExecutorConfig struct {
	SchedulerWorkers int
	ExecutionWorkers int
	MaxQueueSize     int
}

// DefaultExecutorConfig returns default executor configuration
func DefaultExecutorConfig() *ExecutorConfig {
	return &ExecutorConfig{
		SchedulerWorkers: 3,
		ExecutionWorkers: 3,
		MaxQueueSize:     100,
	}
}

// SubagentExecutor manages subagent execution with dual thread pool architecture
type SubagentExecutor struct {
	config          *ExecutorConfig
	schedulerPool   *PoolWrapper
	executionPool   *PoolWrapper
	results         map[string]*SubagentResult
	resultMutex     sync.RWMutex
	backgroundTasks map[string]context.CancelFunc
	taskMutex       sync.RWMutex
	mu              sync.Mutex
	running         bool
}

// NewSubagentExecutor creates a new subagent executor
func NewSubagentExecutor(config *ExecutorConfig) *SubagentExecutor {
	if config == nil {
		config = DefaultExecutorConfig()
	}

	return &SubagentExecutor{
		config:          config,
		schedulerPool:   NewPoolWrapper(config.SchedulerWorkers),
		executionPool:   NewPoolWrapper(config.ExecutionWorkers),
		results:         make(map[string]*SubagentResult),
		backgroundTasks: make(map[string]context.CancelFunc),
	}
}

// Start initializes the executor pools
func (e *SubagentExecutor) Start() {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.running {
		return
	}

	e.schedulerPool.Start()
	e.executionPool.Start()
	e.running = true
}

// Stop gracefully shuts down the executor
func (e *SubagentExecutor) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.running {
		return
	}

	// Cancel all background tasks
	e.taskMutex.Lock()
	for taskID, cancel := range e.backgroundTasks {
		cancel()
		delete(e.backgroundTasks, taskID)
	}
	e.taskMutex.Unlock()

	// Stop pools
	e.schedulerPool.Stop()
	e.executionPool.Stop()
	e.running = false
}

// IsRunning returns true if the executor is running
func (e *SubagentExecutor) IsRunning() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// Execute runs a subagent task synchronously
// This is a placeholder that will be integrated with the actual agent execution
func (e *SubagentExecutor) Execute(ctx context.Context, config *SubagentConfig, prompt string) (*SubagentResult, error) {
	if !e.IsRunning() {
		return nil, fmt.Errorf("executor is not running")
	}

	// Validate config
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	// Create result
	taskID := generateTaskID()
	result := NewSubagentResult(taskID, generateTraceID())

	e.resultMutex.Lock()
	e.results[taskID] = result
	e.resultMutex.Unlock()

	// Execute synchronously
	result.SetStatus(StatusRunning)
	result.SetResult(fmt.Sprintf("Executed with config: %s, prompt: %s", config.Name, prompt))

	return result, nil
}

// ExecuteAsync runs a subagent task asynchronously
func (e *SubagentExecutor) ExecuteAsync(ctx context.Context, config *SubagentConfig, prompt string) (string, error) {
	if !e.IsRunning() {
		return "", fmt.Errorf("executor is not running")
	}

	// Validate config
	if err := config.Validate(); err != nil {
		return "", fmt.Errorf("invalid config: %w", err)
	}

	// Create result
	taskID := generateTaskID()
	result := NewSubagentResult(taskID, generateTraceID())

	e.resultMutex.Lock()
	e.results[taskID] = result
	e.resultMutex.Unlock()

	// Create cancelable context
	taskCtx, cancel := context.WithTimeout(ctx, time.Duration(config.TimeoutSeconds)*time.Second)
	_ = taskCtx // Will be used in actual implementation

	e.taskMutex.Lock()
	e.backgroundTasks[taskID] = cancel
	e.taskMutex.Unlock()

	// Submit to execution pool
	err := e.executionPool.Submit(func() {
		defer func() {
			e.taskMutex.Lock()
			delete(e.backgroundTasks, taskID)
			e.taskMutex.Unlock()
			cancel()
		}()

		result.SetStatus(StatusRunning)
		// Placeholder for actual execution
		result.SetResult(fmt.Sprintf("Async executed with config: %s, prompt: %s", config.Name, prompt))
	})

	if err != nil {
		result.SetError(err.Error(), StatusFailed)
		return "", err
	}

	return taskID, nil
}

// GetResult retrieves the result of a task
func (e *SubagentExecutor) GetResult(taskID string) (*SubagentResult, bool) {
	e.resultMutex.RLock()
	defer e.resultMutex.RUnlock()

	result, ok := e.results[taskID]
	return result, ok
}

// CancelTask cancels a running background task
func (e *SubagentExecutor) CancelTask(taskID string) error {
	e.taskMutex.Lock()
	defer e.taskMutex.Unlock()

	cancel, ok := e.backgroundTasks[taskID]
	if !ok {
		return fmt.Errorf("task %s not found", taskID)
	}

	cancel()
	delete(e.backgroundTasks, taskID)

	// Update result status
	e.resultMutex.Lock()
	if result, exists := e.results[taskID]; exists {
		result.SetError("task canceled", StatusFailed)
	}
	e.resultMutex.Unlock()

	return nil
}

// GetActiveTasks returns the number of active background tasks
func (e *SubagentExecutor) GetActiveTasks() int {
	e.taskMutex.RLock()
	defer e.taskMutex.RUnlock()
	return len(e.backgroundTasks)
}

// generateTaskID generates a unique task ID
func generateTaskID() string {
	return fmt.Sprintf("task-%d", time.Now().UnixNano())
}

// generateTraceID generates a unique trace ID
func generateTraceID() string {
	return fmt.Sprintf("trace-%d", time.Now().UnixNano())
}

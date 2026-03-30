package subagent

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPoolWrapper_Lifecycle(t *testing.T) {
	pool := NewPoolWrapper(2)

	// Initially not running
	assert.False(t, pool.IsRunning())

	// Start the pool
	pool.Start()
	assert.True(t, pool.IsRunning())

	// Submit a task
	executed := false
	err := pool.Submit(func() {
		executed = true
	})
	require.NoError(t, err)

	// Wait for execution
	time.Sleep(100 * time.Millisecond)
	assert.True(t, executed, "task should be executed")

	// Stop the pool
	pool.Stop()
	assert.False(t, pool.IsRunning())
}

func TestPoolWrapper_MultipleTasks(t *testing.T) {
	pool := NewPoolWrapper(3)
	pool.Start()
	defer pool.Stop()

	counter := 0
	var mu sync.Mutex

	// Submit multiple tasks
	for i := 0; i < 10; i++ {
		err := pool.Submit(func() {
			mu.Lock()
			counter++
			mu.Unlock()
			time.Sleep(50 * time.Millisecond)
		})
		require.NoError(t, err)
	}

	// Wait for all tasks to complete
	time.Sleep(500 * time.Millisecond)
	assert.Equal(t, 10, counter, "all tasks should be executed")
}

func TestPoolWrapper_SubmitWhenNotRunning(t *testing.T) {
	pool := NewPoolWrapper(2)

	// Submit without starting
	err := pool.Submit(func() {})
	assert.Error(t, err, "should error when pool is not running")
	assert.Contains(t, err.Error(), "not running")
}

func TestPoolWrapper_SubmitAfterStop(t *testing.T) {
	pool := NewPoolWrapper(2)
	pool.Start()
	pool.Stop()

	// Submit after stopping
	err := pool.Submit(func() {})
	assert.Error(t, err, "should error when pool is stopped")
}

func TestPoolWrapper_ConcurrentStart(t *testing.T) {
	pool := NewPoolWrapper(2)

	// Start multiple times concurrently
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pool.Start()
		}()
	}
	wg.Wait()

	assert.True(t, pool.IsRunning())
	pool.Stop()
}

func TestNewSubagentExecutor_DefaultConfig(t *testing.T) {
	executor := NewSubagentExecutor(nil)

	assert.NotNil(t, executor)
	assert.NotNil(t, executor.config)
	assert.Equal(t, 3, executor.config.SchedulerWorkers)
	assert.Equal(t, 3, executor.config.ExecutionWorkers)
	assert.Equal(t, 100, executor.config.MaxQueueSize)
}

func TestSubagentExecutor_Lifecycle(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())

	// Initially not running
	assert.False(t, executor.IsRunning())

	// Start executor
	executor.Start()
	assert.True(t, executor.IsRunning())

	// Stop executor
	executor.Stop()
	assert.False(t, executor.IsRunning())
}

func TestSubagentExecutor_ConcurrentStart(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			executor.Start()
		}()
	}
	wg.Wait()

	assert.True(t, executor.IsRunning())
	executor.Stop()
}

func TestSubagentExecutor_Execute(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	config := &SubagentConfig{
		Name:            "test-subagent",
		Description:     "Test subagent",
		SystemPrompt:    "You are a test subagent",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	}

	ctx := context.Background()
	result, err := executor.Execute(ctx, config, "test prompt")

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, StatusCompleted, result.GetStatus())
	assert.Contains(t, result.Result, "test-subagent")
	assert.Contains(t, result.Result, "test prompt")
}

func TestSubagentExecutor_Execute_InvalidConfig(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	config := &SubagentConfig{
		Name:           "test",
		MaxTurns:       -1, // Invalid
		TimeoutSeconds: 60,
	}

	ctx := context.Background()
	_, err := executor.Execute(ctx, config, "test")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid config")
}

func TestSubagentExecutor_Execute_NotRunning(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	// Don't start

	config := &SubagentConfig{
		Name:           "test",
		MaxTurns:       10,
		TimeoutSeconds: 60,
	}

	ctx := context.Background()
	_, err := executor.Execute(ctx, config, "test")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not running")
}

func TestSubagentExecutor_ExecuteAsync(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	config := &SubagentConfig{
		Name:            "async-test",
		SystemPrompt:    "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	}

	ctx := context.Background()
	taskID, err := executor.ExecuteAsync(ctx, config, "async test")

	require.NoError(t, err)
	assert.NotEmpty(t, taskID)

	// Wait for async execution
	time.Sleep(200 * time.Millisecond)

	result, ok := executor.GetResult(taskID)
	assert.True(t, ok)
	assert.NotNil(t, result)
	assert.Equal(t, StatusCompleted, result.GetStatus())
}

func TestSubagentExecutor_ExecuteAsync_Cancel(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	config := &SubagentConfig{
		Name:            "cancel-test",
		SystemPrompt:    "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	}

	ctx := context.Background()
	taskID, err := executor.ExecuteAsync(ctx, config, "test")

	require.NoError(t, err)

	// Cancel immediately
	err = executor.CancelTask(taskID)
	require.NoError(t, err)

	result, ok := executor.GetResult(taskID)
	assert.True(t, ok)
	assert.Equal(t, StatusFailed, result.GetStatus())
	assert.Contains(t, result.Error, "canceled")
}

func TestSubagentExecutor_GetResult(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	config := &SubagentConfig{
		Name:            "result-test",
		SystemPrompt:    "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	}

	ctx := context.Background()
	taskID, err := executor.ExecuteAsync(ctx, config, "test")
	require.NoError(t, err)

	// Wait for execution
	time.Sleep(200 * time.Millisecond)

	result, ok := executor.GetResult(taskID)
	assert.True(t, ok)
	assert.NotNil(t, result)
	assert.Equal(t, taskID, result.TaskID)

	// Non-existent task
	_, ok = executor.GetResult("non-existent")
	assert.False(t, ok)
}

func TestSubagentExecutor_GetActiveTasks(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	assert.Equal(t, 0, executor.GetActiveTasks())

	config := &SubagentConfig{
		Name:            "active-test",
		SystemPrompt:    "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  5,
		DisallowedTools: []string{"task"},
	}

	ctx := context.Background()

	// Start multiple async tasks
	for i := 0; i < 3; i++ {
		_, err := executor.ExecuteAsync(ctx, config, "test")
		require.NoError(t, err)
	}

	// Should have active tasks
	assert.Greater(t, executor.GetActiveTasks(), 0)

	// Wait for tasks to complete
	time.Sleep(time.Second)
}

func TestSubagentExecutor_Stop_CancelsTasks(t *testing.T) {
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()

	config := &SubagentConfig{
		Name:            "stop-test",
		SystemPrompt:    "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	}

	ctx := context.Background()
	taskID, err := executor.ExecuteAsync(ctx, config, "test")
	require.NoError(t, err)

	// Give the task a moment to start
	time.Sleep(10 * time.Millisecond)

	// Stop executor (should cancel tasks)
	executor.Stop()

	// Task should be canceled or completed
	result, ok := executor.GetResult(taskID)
	assert.True(t, ok)
	// Task might complete before stop, so just check it's in a terminal state
	assert.True(t, result.IsTerminal(), "result should be in terminal state")
}

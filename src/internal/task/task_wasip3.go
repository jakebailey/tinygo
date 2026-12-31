//go:build exec.wasip3

package task

import (
	"sync/atomic"
	"unsafe"
)

// Threads are cooperative in wasip3. A thread only stops running at a call that
// blocks or yields, so every other thread is suspended while the GC runs. There
// is no need to signal them. The stack of a suspended thread is scanned
// completely, because its stack pointer is not known.

// If true, print verbose debug logs.
const verbose = false

// A pthread_t is a pointer in wasi-libc.
type threadID unsafe.Pointer

//go:extern __stack_high
var stackHighSymbol [0]byte

//go:extern __stack_low
var stackLowSymbol [0]byte

// Scheduler-specific state.
type state struct {
	// Goroutine ID. The number here is not really significant and after a while
	// it could wrap around. But it is useful for debugging.
	id uintptr

	// Thread ID, pthread_t or similar (typically implemented as a pointer).
	thread threadID

	// Highest address of the stack. It is stored when the goroutine starts, and
	// is needed to be able to scan the stack.
	stackTop uintptr

	// Lowest address of the stack when suspended in a blocking call.
	stackBottom uintptr

	// Size of the stack, when known. Used to scan the stacks of suspended
	// threads.
	stackSize uintptr

	// Next and previous task in the activeTasks queue.
	QueueNext *Task
	queuePrev *Task

	// Next task in the list of tasks started by the host.
	adoptNext *Task

	// Arguments of the goroutine. The C code that starts the thread keeps this
	// pointer in a WebAssembly local, which the GC cannot see. Keep it
	// reachable through the task instead.
	args unsafe.Pointer

	// Semaphore to pause/resume the thread atomically.
	pauseSem Semaphore
}

// Goroutine counter, starting at 0 for the main goroutine.
var goroutineID atomic.Uintptr

var numCPU int32

var mainTask Task

// Queue of tasks (see QueueNext) that currently exist in the program.
var activeTasks = &mainTask
var activeTaskCount uint32 = 1
var activeTaskLock PMutex
var mainExitedByGoexit bool

// Tasks that the host started after the first one. They share the main thread's
// TLS, so each is found by its stack. No lock is needed.
var adoptedTasks *Task

func OnSystemStack() bool {
	return false
}

// Initialize the main goroutine state. Must be called by the runtime on
// startup, before starting any other goroutines.
func Init(sp uintptr) {
	mainTask.state.stackTop = mainStackTop(sp)
	mainTask.state.stackSize = mainStackSize()
	tinygo_task_init(&mainTask, &mainTask.state.thread, &numCPU)
}

// Return the task struct for the current thread.
func Current() *Task {
	t := (*Task)(tinygo_task_current())
	if t == nil {
		t = currentFallback()
	}
	return t
}

// Code that runs before task.Init is part of the main thread. A task that the
// host started is the one whose stack has the stack pointer.
func currentFallback() *Task {
	if adoptedTasks != nil {
		sp := uintptr(stacksave())
		for t := adoptedTasks; t != nil; t = t.state.adoptNext {
			if sp < t.state.stackTop && sp >= t.state.stackTop-t.state.stackSize {
				return t
			}
		}
	}
	return &mainTask
}

func NumGoroutine() int {
	activeTaskLock.Lock()
	count := activeTaskCount
	activeTaskLock.Unlock()
	return int(count)
}

// Pause pauses the current task, until it is resumed by another task.
// It is possible that another task has called Resume() on the task before it
// hits Pause(), in which case the task won't be paused but continues
// immediately.
func Pause() {
	t := Current()
	if verbose {
		println("*** pause:  ", t.state.id)
	}
	t.state.pauseSem.Wait()
}

// Resume the given task.
// It is legal to resume a task before it gets paused, it means that the next
// call to Pause() won't pause but will continue immediately.
func (t *Task) Resume() {
	if verbose {
		println("*** resume: ", t.state.id)
	}
	t.state.pauseSem.Post()
}

//export tinygo_task_exited
func taskExited(t *Task) {
	if verbose {
		println("*** exit:", t.state.id)
	}

	if exit(t) {
		runtimeFatal("all goroutines are asleep - deadlock!")
	}
}

func exit(t *Task) bool {
	exitSynctest(t)

	// Remove from the queue.
	activeTaskLock.Lock()
	found := removeActiveTask(t)
	deadlocked := mainExitedByGoexit && activeTaskCount == 0
	activeTaskLock.Unlock()

	if !found {
		runtimeFatal("taskExited failed")
	}
	return deadlocked
}

// addActiveTask adds t to the front of activeTasks. The caller holds activeTaskLock.
func addActiveTask(t *Task) {
	t.state.QueueNext = activeTasks
	t.state.queuePrev = nil
	if activeTasks != nil {
		activeTasks.state.queuePrev = t
	}
	activeTasks = t
	activeTaskCount++
}

// removeActiveTask removes t from activeTasks and reports whether it was there.
// The caller holds activeTaskLock.
func removeActiveTask(t *Task) bool {
	prev, next := t.state.queuePrev, t.state.QueueNext
	if prev == nil && activeTasks != t {
		return false
	}
	if prev != nil {
		prev.state.QueueNext = next
	} else {
		activeTasks = next
	}
	if next != nil {
		next.state.queuePrev = prev
	}
	t.state.QueueNext = nil
	t.state.queuePrev = nil
	activeTaskCount--
	return true
}

func otherTasks(current *Task) uint32 {
	if activeTaskCount == 0 {
		return 0
	}
	return activeTaskCount - 1
}

// Goexit exits the current task. If this is the main task and there are no other
// goroutines, it reports a deadlock.
func Goexit() {
	t := Current()
	if t == &mainTask {
		activeTaskLock.Lock()
		noOtherTasks := otherTasks(t) == 0
		if !noOtherTasks {
			mainExitedByGoexit = true
		}
		activeTaskLock.Unlock()
		if noOtherTasks {
			runtimeFatal("all goroutines are asleep - deadlock!")
		}
	}
	if exit(t) {
		runtimeFatal("all goroutines are asleep - deadlock!")
	}
	tinygo_task_exit()
}

func CoroExit(next *Task) {
	t := Current()
	synctestTaskWake(next)
	if exit(t) {
		runtimeFatal("all goroutines are asleep - deadlock!")
	}
	scheduleTaskNoWake(next)
	tinygo_task_exit()
}

// Yield yields the current thread to the host scheduler.
func Yield() {
	sched_yield()
}

// mallocEnd is implemented by the runtime.
func mallocEnd(addr uintptr) uintptr

// AdoptThread makes a task of the calling host task. The first one is the main
// task. It must run first in the export, because the GC needs the stack.
func AdoptThread() {
	sp := uintptr(stacksave())
	size := mainStackSize()
	// The task hook of wasi-libc uses the main stack when it is free, and
	// otherwise a malloc block. The stack pointer can be at the block end.
	var top uintptr
	if high := uintptr(unsafe.Pointer(&stackHighSymbol)); sp <= high && sp >= high-size {
		top = high
	} else {
		top = mallocEnd(sp - 1)
		if top < sp || top-sp > size {
			// This is not such a stack.
			top = (sp + 16) &^ 15
		}
	}
	t := &Task{}
	t.state.id = goroutineID.Add(1)
	t.state.stackTop = top
	t.state.stackSize = size
	activeTaskLock.Lock()
	addActiveTask(t)
	t.state.adoptNext = adoptedTasks
	adoptedTasks = t
	activeTaskLock.Unlock()
}

// ReleaseThread ends the task that AdoptThread made, when the export returns.
func ReleaseThread() {
	t := Current()
	if t == &mainTask {
		return
	}
	for q := &adoptedTasks; *q != nil; q = &(*q).state.adoptNext {
		if *q == t {
			*q = t.state.adoptNext
			break
		}
	}
	exit(t)
}

// mainStackTop returns the highest address of the stack of the main thread. The
// current stack pointer is not enough: the frames of the callers have values
// that must be scanned too.
func mainStackTop(sp uintptr) uintptr {
	high := uintptr(unsafe.Pointer(&stackHighSymbol))
	low := uintptr(unsafe.Pointer(&stackLowSymbol))
	if sp >= low && sp <= high {
		return high
	}
	// The stack was allocated by the task hook, so the size is not known.
	return (sp + 15) &^ 15
}

func mainStackSize() uintptr {
	return uintptr(unsafe.Pointer(&stackHighSymbol)) - uintptr(unsafe.Pointer(&stackLowSymbol))
}

//export llvm.stacksave.p0
func stacksave() unsafe.Pointer

// Stop the world and scan all roots. After calling this function,
// GCResumeWorld needs to be called once.
//
//go:noheap
func GCStopWorldAndScan() {
	current := Current()

	// The GC can start before a stack has a task, such as in the task hook.
	// Current is then the main task, which is suspended and must be scanned.
	sp := uintptr(stacksave())
	inCurrent := current.state.stackTop != 0 && sp <= current.state.stackTop &&
		(current.state.stackSize == 0 || current.state.stackTop-sp <= current.state.stackSize)
	if !inCurrent && current == &mainTask && current.state.stackTop != 0 {
		current = nil
	}

	// Don't allow threads to start or exit during the scan.
	activeTaskLock.Lock()

	for t := activeTasks; t != nil; t = t.state.QueueNext {
		if t != current && t.state.stackTop != 0 {
			// The stack of the main thread starts at the bottom of memory.
			var low uintptr
			if t.state.stackTop > t.state.stackSize {
				low = t.state.stackTop - t.state.stackSize
			}
			// A thread that suspended in a futex knows where its stack ends.
			if sp := t.state.stackBottom; sp > low && sp <= t.state.stackTop {
				low = sp
			}
			// The range must be aligned to a pointer.
			low = (low + 3) &^ 3
			top := t.state.stackTop &^ 3
			if low < top {
				markRoots(low, top)
			}
		}
	}

	// Scan the stack of the current thread.
	if current != nil {
		top := current.state.stackTop
		if top == 0 {
			// The GC was started before task.Init.
			top = uintptr(unsafe.Pointer(&stackHighSymbol))
		}
		markRoots(sp&^3, top&^3)
	}

	// Scan all globals (implemented in the runtime).
	gcScanGlobals()
}

// After the GC is done scanning, allow threads to start and exit again.
//
//go:noheap
func GCResumeWorld() {
	activeTaskLock.Unlock()
}

// Start a new thread.
func start(fn uintptr, args unsafe.Pointer, stackSize uintptr) {
	t := &Task{}
	inheritSynctest(t)
	t.state.id = goroutineID.Add(1)
	t.state.stackSize = stackSize
	t.state.args = args
	if verbose {
		println("*** start:  ", t.state.id, "from", Current().state.id)
	}

	// Add the task to the list before starting the thread. Creating a thread
	// allocates memory, which may start a GC cycle that needs activeTaskLock.
	// The GC skips tasks that did not set their stack yet.
	activeTaskLock.Lock()
	addActiveTask(t)
	activeTaskLock.Unlock()

	errCode := tinygo_task_start(fn, args, t, &t.state.thread, &t.state.stackTop, stackSize)
	if errCode != 0 {
		println("thread start error:", errCode)
		runtimeFatal("could not start thread")
	}
}

//export tinygo_task_set_suspended_sp
func setSuspendedSP(sp uintptr) {
	Current().state.stackBottom = sp
}

// MarkSuspended records the caller's stack pointer before a blocking call, so
// the GC skips the unused stack. Call it with false when the call returns.
//
//go:noinline
func MarkSuspended(suspended bool) {
	if suspended {
		Current().state.stackBottom = uintptr(stacksave())
	} else {
		Current().state.stackBottom = 0
	}
}

//go:linkname markRoots runtime.markRoots
func markRoots(start, end uintptr)

// Scan globals, implemented in the runtime package.
func gcScanGlobals()

// Return the highest address of the current stack.
func StackTop() uintptr {
	return Current().state.stackTop
}

//go:linkname tinygo_task_init tinygo_task_init
func tinygo_task_init(t *Task, thread *threadID, numCPU *int32)

//go:linkname tinygo_task_start tinygo_task_start
func tinygo_task_start(fn uintptr, args unsafe.Pointer, t *Task, thread *threadID, stackTop *uintptr, stackSize uintptr) int32

//go:linkname tinygo_task_exit tinygo_task_exit_thread
func tinygo_task_exit()

//export tinygo_task_current
func tinygo_task_current() unsafe.Pointer

//export sched_yield
func sched_yield() int32

func NumCPU() int {
	return int(numCPU)
}

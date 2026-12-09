//go:build none

// This file is included on Darwin and Linux (despite the //go:build line above).

#define _GNU_SOURCE
#define _XOPEN_SOURCE
#include <signal.h>
#include <unistd.h>
#include <stdint.h>
#include <ucontext.h>
#include <string.h>

void tinygo_handle_fatal_signal(int sig, uintptr_t addr);

// tinygo_sigpanic is defined in Go. It turns a signal into a Go panic
// that can be recovered with recover(). The signal number is passed via
// the tinygo_caught_signal global.
void tinygo_sigpanic(void);

// Set by the signal handler before redirecting to tinygo_sigpanic.
int tinygo_caught_signal;

#if defined(__linux__) && (defined(__x86_64__) || defined(__aarch64__))
extern const uint8_t tinygo_llvm_faultmaps[] __asm__("__LLVM_FaultMaps") __attribute__((weak));

// Look up a faulting PC in LLVM's FaultMap section (version 1).
// Returns the handler PC if found, or 0 otherwise.
static uintptr_t lookup_faultmap_handler(uintptr_t pc) {
	const uint8_t *p = tinygo_llvm_faultmaps;
	if (p == NULL || p[0] != 1) {
		return 0;
	}
	uint32_t num_funcs = 0;
	memcpy(&num_funcs, p + 4, sizeof(num_funcs));
	p += 8;
	for (uint32_t i = 0; i < num_funcs; i++) {
		uint64_t fn_addr = 0;
		uint32_t num_faults = 0;
		memcpy(&fn_addr, p, sizeof(fn_addr));
		memcpy(&num_faults, p + 8, sizeof(num_faults));
		p += 16;
		if (pc >= (uintptr_t)fn_addr) {
			for (uint32_t j = 0; j < num_faults; j++) {
				uint32_t fault_off = 0;
				uint32_t handler_off = 0;
				memcpy(&fault_off, p + (size_t)j * 12 + 4, sizeof(fault_off));
				memcpy(&handler_off, p + (size_t)j * 12 + 8, sizeof(handler_off));
				if ((uintptr_t)fn_addr + fault_off == pc) {
					return (uintptr_t)fn_addr + handler_off;
				}
			}
		}
		p += (size_t)num_faults * 12;
	}
	return 0;
}

static int redirect_to_faultmap_handler(int sig, ucontext_t *uctx) {
	if (sig != SIGSEGV && sig != SIGBUS) {
		return 0;
	}
	uintptr_t pc = 0;
#if __x86_64__
	pc = uctx->uc_mcontext.gregs[REG_RIP];
#elif __aarch64__
	pc = uctx->uc_mcontext.pc;
#endif
	uintptr_t handler = lookup_faultmap_handler(pc);
	if (handler == 0) {
		return 0;
	}
#if __x86_64__
	uctx->uc_mcontext.gregs[REG_RIP] = handler;
#elif __aarch64__
	uctx->uc_mcontext.pc = handler;
#endif
	return 1;
}
#endif

// Whether sigpanic-based recovery is supported for the current
// architecture. Set to 0 on architectures where we can't reliably
// modify the ucontext to redirect execution.
static int can_sigpanic(void) {
#if defined(__x86_64__) || defined(__i386__) || defined(__aarch64__) || defined(__arm64__) || defined(__arm__) || defined(__mips__)
	return 1;
#else
	return 0;
#endif
}

// Try to redirect execution from the signal handler to tinygo_sigpanic.
// Returns 1 on success, 0 if the architecture doesn't support it.
static int redirect_to_sigpanic(int sig, ucontext_t *uctx) {
	if (!can_sigpanic()) {
		return 0;
	}
	tinygo_caught_signal = sig;

#if __APPLE__
	#if __arm64__
		// ARM64: set LR to the faulting PC (as return address), set PC to sigpanic
		uctx->uc_mcontext->__ss.__lr = uctx->uc_mcontext->__ss.__pc;
		uctx->uc_mcontext->__ss.__pc = (uint64_t)&tinygo_sigpanic;
	#elif __x86_64__
		// x86_64: push the faulting PC onto the stack, set RIP to sigpanic
		uintptr_t sp = uctx->uc_mcontext->__ss.__rsp;
		sp -= sizeof(uintptr_t);
		*(uintptr_t *)sp = uctx->uc_mcontext->__ss.__rip;
		uctx->uc_mcontext->__ss.__rsp = sp;
		uctx->uc_mcontext->__ss.__rip = (uint64_t)&tinygo_sigpanic;
	#else
		return 0;
	#endif
#elif __linux__
	#if __x86_64__
		uintptr_t sp = uctx->uc_mcontext.gregs[REG_RSP];
		sp -= sizeof(uintptr_t);
		*(uintptr_t *)sp = uctx->uc_mcontext.gregs[REG_RIP];
		uctx->uc_mcontext.gregs[REG_RSP] = sp;
		uctx->uc_mcontext.gregs[REG_RIP] = (uintptr_t)&tinygo_sigpanic;
	#elif __i386__
		uintptr_t sp = uctx->uc_mcontext.gregs[REG_ESP];
		sp -= sizeof(uintptr_t);
		*(uintptr_t *)sp = uctx->uc_mcontext.gregs[REG_EIP];
		uctx->uc_mcontext.gregs[REG_ESP] = sp;
		uctx->uc_mcontext.gregs[REG_EIP] = (uintptr_t)&tinygo_sigpanic;
	#elif __aarch64__
		uctx->uc_mcontext.regs[30] = uctx->uc_mcontext.pc; // LR = faulting PC
		uctx->uc_mcontext.pc = (uintptr_t)&tinygo_sigpanic;
	#elif __arm__
		uctx->uc_mcontext.arm_lr = uctx->uc_mcontext.arm_pc;
		uctx->uc_mcontext.arm_pc = (uintptr_t)&tinygo_sigpanic;
	#elif defined(__mips__)
		// MIPS: set RA (gregs[31]) to the faulting PC, set PC to sigpanic.
		uctx->uc_mcontext.gregs[31] = uctx->uc_mcontext.pc;
		uctx->uc_mcontext.pc = (uintptr_t)&tinygo_sigpanic;
	#else
		return 0;
	#endif
#else
	return 0;
#endif

	return 1;
}

static void signal_handler(int sig, siginfo_t *info, void *context) {
	ucontext_t* uctx = context;

#if defined(__linux__) && (defined(__x86_64__) || defined(__aarch64__))
	if (redirect_to_faultmap_handler(sig, uctx)) {
		return;
	}
#endif

	// Try to redirect to sigpanic for a recoverable panic.
	if (redirect_to_sigpanic(sig, uctx)) {
		return; // return from signal handler; execution resumes at sigpanic
	}

	// Fallback: reset handler to default so re-raising terminates, then
	// extract the faulting address and call the fatal handler.
	struct sigaction dact;
	memset(&dact, 0, sizeof(dact));
	dact.sa_handler = SIG_DFL;
	sigaction(sig, &dact, NULL);
	uintptr_t addr = 0;
	#if __APPLE__
		#if __arm64__
			addr = uctx->uc_mcontext->__ss.__pc;
		#elif __x86_64__
			addr = uctx->uc_mcontext->__ss.__rip;
		#else
			#error unknown architecture
		#endif
	#elif __linux__
		// Note: this can probably be simplified using the MC_PC macro in musl,
		// but this works for now.
		#if __arm__
			addr = uctx->uc_mcontext.arm_pc;
		#elif __i386__
			addr = uctx->uc_mcontext.gregs[REG_EIP];
		#elif __x86_64__
			addr = uctx->uc_mcontext.gregs[REG_RIP];
		#else // aarch64, mips, maybe others
			addr = uctx->uc_mcontext.pc;
		#endif
	#else
		#error unknown platform
	#endif
	tinygo_handle_fatal_signal(sig, addr);
}

void tinygo_register_fatal_signals(void) {
	struct sigaction act = { 0 };
	// SA_SIGINFO provides the ucontext_t needed to inspect and redirect PC.
	act.sa_flags = SA_SIGINFO;
	act.sa_sigaction = &signal_handler;

	// Register the signal handler for common issues. There are more signals,
	// which can be added if needed.
	sigaction(SIGBUS, &act, NULL);
	sigaction(SIGFPE, &act, NULL);
	sigaction(SIGILL, &act, NULL);
	sigaction(SIGSEGV, &act, NULL);
}

// gate-meter EVENTS -- PROGRAM ARGS... runs PROGRAM with user-mode PMU counters and writes their totals to fd 3,
// one value per event, with * after a value the kernel multiplexed. EVENTS is a comma list of "cycles" and raw configs in hex.
// Strict judging wraps solutions in it; it exits as PROGRAM did.
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <linux/audit.h>
#include <linux/filter.h>
#include <linux/perf_event.h>
#include <linux/seccomp.h>
#include <stddef.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <sys/syscall.h>
#include <sys/wait.h>
#include <unistd.h>

#define REPORT 3
#define MAX_EVENTS 8

// A program that opened counters of its own would multiplex the meter's group, which reads as a host that lost its setup.
static int deny_perf(void) {
	struct sock_filter f[] = {
		BPF_STMT(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, arch)),
		BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, AUDIT_ARCH_X86_64, 0, 3),
		BPF_STMT(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, nr)),
		// perf_event_open is 298 on x86-64 and x32, 336 on i386.
		BPF_STMT(BPF_ALU | BPF_AND | BPF_K, ~0x40000000u),
		BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, 298, 2, 3),
		BPF_STMT(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, nr)),
		BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, 336, 0, 1),
		BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ERRNO | EACCES),
		BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ALLOW),
	};
	struct sock_fprog prog = {.len = sizeof f / sizeof f[0], .filter = f};
	if (prctl(PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != 0) return -1;
	return prctl(PR_SET_SECCOMP, SECCOMP_MODE_FILTER, &prog);
}

static void fail(const char *what) {
	dprintf(REPORT, "error: %s: %s\n", what, strerror(errno));
	_exit(125);
}

int main(int argc, char **argv) {
	if (argc < 4 || strcmp(argv[2], "--") != 0) {
		dprintf(REPORT, "error: usage: gate-meter EVENTS -- PROGRAM ARGS...\n");
		return 125;
	}
	int go[2];
	if (pipe2(go, O_CLOEXEC) != 0) fail("pipe");
	pid_t child = fork();
	if (child < 0) fail("fork");
	if (child == 0) {
		char c;
		close(REPORT);
		close(go[1]);
		// Counters attach before exec; EOF means they are open.
		if (read(go[0], &c, 1) != 0) _exit(126);
		if (deny_perf() != 0) _exit(126);
		execvp(argv[3], argv + 3);
		_exit(127);
	}
	close(go[0]);
	int fd[MAX_EVENTS], n = 0;
	for (char *tok = strtok(argv[1], ","); tok; tok = strtok(NULL, ",")) {
		if (n == MAX_EVENTS) {
			errno = E2BIG;
			kill(child, SIGKILL);
			fail("events");
		}
		struct perf_event_attr a;
		memset(&a, 0, sizeof a);
		a.size = sizeof a;
		if (strcmp(tok, "cycles") == 0) {
			a.type = PERF_TYPE_HARDWARE;
			a.config = PERF_COUNT_HW_CPU_CYCLES;
		} else {
			a.type = PERF_TYPE_RAW;
			a.config = strtoull(tok, NULL, 16);
		}
		// One group: the counters run together or not at all, and a group that does not fit shows as multiplexed.
		a.disabled = n == 0;
		a.enable_on_exec = 1;
		a.exclude_kernel = 1;
		a.exclude_hv = 1;
		a.inherit = 1;
		a.read_format = PERF_FORMAT_TOTAL_TIME_ENABLED | PERF_FORMAT_TOTAL_TIME_RUNNING;
		fd[n] = (int)syscall(SYS_perf_event_open, &a, child, -1, n == 0 ? -1 : fd[0], PERF_FLAG_FD_CLOEXEC);
		if (fd[n] < 0) {
			kill(child, SIGKILL);
			fail("perf_event_open");
		}
		n++;
	}
	// The program runs as the same user and could otherwise write the report through /proc/<pid>/fd; set only now,
	// since perf_event_open needs the child dumpable, and it would inherit this until exec.
	if (prctl(PR_SET_DUMPABLE, 0) != 0) {
		kill(child, SIGKILL);
		fail("prctl");
	}
	close(go[1]);
	int status;
	while (waitpid(child, &status, 0) < 0)
		if (errno != EINTR) fail("waitpid");
	for (int i = 0; i < n; i++) {
		uint64_t v[3];
		if (read(fd[i], v, sizeof v) != (ssize_t)sizeof v) fail("read counters");
		dprintf(REPORT, "%s%llu%s", i ? " " : "", (unsigned long long)v[0], v[1] != v[2] ? "*" : "");
	}
	dprintf(REPORT, "\n");
	if (WIFSIGNALED(status)) {
		int sig = WTERMSIG(status);
		sigset_t set;
		sigemptyset(&set);
		sigaddset(&set, sig);
		sigprocmask(SIG_UNBLOCK, &set, NULL);
		signal(sig, SIG_DFL);
		raise(sig);
	}
	return WIFEXITED(status) ? WEXITSTATUS(status) : 125;
}

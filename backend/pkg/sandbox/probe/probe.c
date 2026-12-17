#define _GNU_SOURCE
#include <errno.h>
#include <sched.h>
#include <stdint.h>
#include <stdio.h>
#include <time.h>

int main(void) {
	struct timespec start;
	if (clock_gettime(CLOCK_REALTIME, &start) != 0) {
		perror("clock_gettime");
		return 1;
	}
	struct timespec req = {.tv_sec = 0, .tv_nsec = 500000000}, rem;
	while (nanosleep(&req, &rem) != 0) {
		if (errno != EINTR) {
			perror("nanosleep");
			return 1;
		}
		req = rem;
	}
	cpu_set_t set;
	CPU_ZERO(&set);
	if (sched_getaffinity(0, sizeof(set), &set) != 0) {
		perror("sched_getaffinity");
		return 1;
	}
	int64_t ns = (int64_t)start.tv_sec * 1000000000LL + (int64_t)start.tv_nsec;
	printf("{\"start_ns\":%lld,\"cpus\":\"", (long long)ns);
	int first = 1;
	for (int cpu = 0; cpu < CPU_SETSIZE; cpu++) {
		if (!CPU_ISSET(cpu, &set)) {
			continue;
		}
		int end = cpu;
		while (end + 1 < CPU_SETSIZE && CPU_ISSET(end + 1, &set)) {
			end++;
		}
		if (!first) {
			putchar(',');
		}
		first = 0;
		if (cpu == end) {
			printf("%d", cpu);
		} else {
			printf("%d-%d", cpu, end);
		}
		cpu = end;
	}
	printf("\"}\n");
	return 0;
}

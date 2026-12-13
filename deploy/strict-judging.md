# Strict judging

`judge.mode: strict` judges only on bare-metal cores that give repeatable timing, runs normal tests in
parallel across the judge cores, and re-verifies any borderline test alone on the worker so neighbours'
cache and memory traffic cannot decide a verdict. Gate checks the host (`backend/pkg/hostcheck`) but never
changes it; this guide is the setup those checks expect. No CPU-specific profile, MSR write, PMU counter or
`resctrl` setup is required.

Until every check passes, the worker takes no judging or build jobs, reports not ready on `/ready`, and
logs each failed check. Jobs wait in the queues. Before each job the worker reads the judge cores' steal
time and throttle signal: Intel's `thermal_throttle` counters, or the effective frequency from ACPI CPPC
(`acpi_cppc/feedback_ctrs`). A core with neither fails. The other checks run again every hour. Any failure
pauses judging until the worker restarts.

## Kernel

Pick the judge cores, for example `2-7`, and keep at least one core for everything else.
Kernel command line:

```
nosmt isolcpus=managed_irq,domain,2-7 nohz_full=2-7 rcu_nocbs=2-7 irqaffinity=0-1
```

After a reboot, `lscpu -e` lists the online CPUs, and `/sys/devices/system/cpu/isolated` and
`/sys/devices/system/cpu/nohz_full` show the judge cores. All judge cores must be in one NUMA node.

## Boot-time settings

None of these survive a reboot, so apply them from a boot-time unit.

Frequency: turn turbo off and fix the frequency of every judge core.

```sh
echo 0 > /sys/devices/system/cpu/cpufreq/boost           # AMD and acpi-cpufreq
echo 1 > /sys/devices/system/cpu/intel_pstate/no_turbo   # intel_pstate
for c in 2 3 4 5 6 7; do
  d=/sys/devices/system/cpu/cpu$c/cpufreq
  echo performance > $d/scaling_governor
  echo 2000000 > $d/scaling_max_freq   # a frequency the cooling sustains, in kHz
  echo 2000000 > $d/scaling_min_freq
done
```

Memory and core dumps: turn off transparent huge pages (they make page faults vary between runs) and swap
(page-ins land in CPU and wall time), and replace any piped core dump handler such as `systemd-coredump`:

```sh
echo never > /sys/kernel/mm/transparent_hugepage/enabled
swapoff -a
echo core > /proc/sys/kernel/core_pattern
```

Run the strict worker on a dedicated host (separate from PostgreSQL, API and SeaweedFS), so background
memory traffic from other services cannot contend with solo verification runs.

## Interrupts

`irqaffinity` keeps new IRQs off the judge cores. For a device IRQ that still reaches one (the check names
it), write the other cores to `/proc/irq/<n>/smp_affinity_list` and stop `irqbalance`.

## Docker Compose

Pin `go-judge` exclusively to the judge cores (`cpuset`) and keep `worker` on the remaining cores so the worker and sandbox do not contend:

```yaml
services:
  go-judge:
    cpuset: "2-7"
    mem_limit: 4g
  worker:
    cpuset: "0-1"
    mem_limit: 2g
```

## Gate

Config:

```yaml
go_judge:
  parallelism: 0
judge:
  mode: strict
  cpus: "2-7"
  workers: 6
```

Choose `judge.cpus` to match the host's memory channels and L3 cache: fewer judge cores reduce neighbour
contention (and thus borderline solo re-runs), while more cores increase peak throughput.

## Calibration and solo verification

Once the host checks pass, the worker calibrates (`backend/pkg/calibration`):

1. Benchmark programs (`branchy`, `compute`, `random`, `stream`) run alone to verify repeatable solo timing
   (within 3% for CPU-bound profiles, 10% for memory-bound profiles).
2. With more than one judge core, `branchy` and `compute` run on all judge cores at once to verify per-core
   and cross-core uniformity within 3%.

During judging on multi-core workers:

- Each test first runs in parallel; solutions get a small overshoot past the CPU limit (`clamp(10% TL, 200ms, 1s)`)
  so TLE runs record their real time while the verdict still uses the exact limit.
- A run that finishes within 95% of both its CPU and wall limits stands immediately.
- Any TLE or run above 95% of its CPU or wall limit pauses new parallel work on the worker, drains
  in-flight sandbox runs, and re-runs that single test alone. That solo run decides the verdict and reported
  time, so neither DRAM contention nor L3 cache eviction can cause a false TLE.
- On a single judge core, every run is already alone and verification is skipped.
- For interactive problems, `go-judge` pins the solution, interactor, and pipe proxy to the same judge core
  (as the IOI Technical Checklist recommends), so they alternate on one slot without cross-core migration.

## Time limits

Programs slow down differently from one machine to another, so a limit set elsewhere is not carried over.
A build on a strict worker runs solutions alone and derives every problem's limit on this host, by the
problem's time rule, or by accepted ×2, TLE ×1.5 and 100 ms steps when it has none. The package's own
limit stands only when no accepted solution runs, and the build warns that it is not checked here. Rebuild
problems built elsewhere, or before a hardware change, before they judge here.

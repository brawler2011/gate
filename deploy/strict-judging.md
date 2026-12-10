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

Memory: transparent huge pages make page faults, and so system time, vary between runs of one program.

```sh
echo never > /sys/kernel/mm/transparent_hugepage/enabled
```

Run the strict worker on a dedicated host (separate from PostgreSQL, API and SeaweedFS), so background
memory traffic from other services cannot contend with solo verification runs.

## Interrupts

`irqaffinity` keeps new IRQs off the judge cores. For a device IRQ that still reaches one (the check names
it), write the other cores to `/proc/irq/<n>/smp_affinity_list` and stop `irqbalance`.

## k3s

The go-judge container must own the judge cores. Start k3s with the static CPU manager and reserve the
other cores:

```
--kubelet-arg=cpu-manager-policy=static --kubelet-arg=reserved-system-cpus=0-1
```

Changing the policy requires stopping k3s and deleting the kubelet's `cpu_manager_state` file.
The kubelet then gives a Guaranteed pod's integer CPU requests exclusive cores. Reserving every core
except the judge cores makes those the ones it gives.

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

Chart values: every container in the worker pod needs equal requests and limits, so the pod is Guaranteed.
go-judge requests exactly the judge cores:

```yaml
worker:
  strategy: Recreate
  resources:
    requests: {cpu: 500m, memory: 2Gi}
    limits: {cpu: 500m, memory: 2Gi}
goJudge:
  resources:
    requests: {cpu: 6, memory: 4Gi}
    limits: {cpu: 6, memory: 4Gi}
```

Choose `judge.cpus` to match the host's memory channels and L3 cache: fewer judge cores reduce neighbour
contention (and thus borderline re-runs), while more cores increase peak throughput. Calibration rejects a
core count whose worst-case memory contention exceeds 3.2×.

## Calibration and solo verification

Once the host checks pass, the worker calibrates (`backend/pkg/calibration`):

1. Benchmark programs (`branchy`, `compute`, `random`, `stream`) run alone to verify repeatable solo timing
   (within 3% for CPU-bound profiles, 10% for memory-bound profiles).
2. With more than one judge core, the programs run on all judge cores at once: `branchy` and `compute`
   verify per-core and cross-core uniformity, and the worst loaded/solo slowdown across all profiles sizes
   the parallel hard-limit factor (`max(1.5, 1.25 × slowdown)`, up to `4.0`).

During judging on multi-core workers:

- Each test first runs in parallel with CPU and wall limits scaled by the hard-limit factor.
- A run that finishes within 95% of the CPU limit stands immediately; a run killed at the scaled hard cap
  stands as TLE immediately (it cannot fit in the limit alone).
- Any run between 95% of the CPU limit and the scaled hard cap pauses new parallel work on the worker,
  drains in-flight sandbox runs, and re-runs that single test alone under the exact limit. That solo run
  decides the verdict and reported time.
- On a single judge core, every run is already alone and verification is skipped.

## Time limits

Programs slow down differently from one machine to another, so a limit set elsewhere is not carried over.
A build on a strict worker runs accepted solutions alone and derives every problem's limit on this host, by
the problem's time rule, or by accepted ×2, TLE ×1.5 and 100 ms steps when it has none. The package's own
limit stands only when no accepted solution runs, and the build warns that it is not checked here. Rebuild
problems built elsewhere, or before a hardware change, before they judge here.

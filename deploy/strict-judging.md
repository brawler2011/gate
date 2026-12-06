# Strict judging

`judge.mode: strict` judges only on cores that give repeatable timing, and takes from each run's CPU time
the memory wait its neighbours added. Gate checks the host (`backend/pkg/hostcheck`) but never changes
it; this guide is the setup those checks expect. It needs bare metal with a CPU that has a profile in
`backend/pkg/cpuprofile` (AMD Zen 3 now); a VM cannot set MSRs, use resctrl or count these events.

Until every check passes, the worker takes no judging or build jobs, reports not ready on
`/ready`, and logs each failed check. Jobs wait in the queues. Before each job the worker reads the
judge cores' steal time and throttle signal: Intel's `thermal_throttle` counters, or the effective
frequency from ACPI CPPC (`acpi_cppc/feedback_ctrs`). A core with neither fails. The other checks run
again every hour. Any failure, or a run whose counters show the setup lost, pauses judging until the
worker restarts.

## Kernel

Pick the judge cores, for example `2-7`, and keep at least one core for everything else.
Kernel command line:

```
nosmt isolcpus=managed_irq,domain,2-7 nohz_full=2-7 rcu_nocbs=2-7 irqaffinity=0-1 nmi_watchdog=0
```

After a reboot, `lscpu -e` lists the online CPUs, and `/sys/devices/system/cpu/isolated` and
`/sys/devices/system/cpu/nohz_full` show the judge cores. All judge cores must be in one NUMA node.
The NMI watchdog would hold one of the PMU counters that every run needs.

## Boot-time settings

None of these survive a reboot, so apply them from a boot-time unit, in this order.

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
Solutions count only user-mode events, so performance counters must be open to every user.

```sh
echo never > /sys/kernel/mm/transparent_hugepage/enabled
sysctl kernel.perf_event_paranoid=2
```

Prefetchers: hardware prefetch timing depends on load, which makes CPU time drift. On Zen 3, XMRig's
`ryzen_19h` MSR preset turns them off (`msr-tools`; bit 5 of C001_1021 keeps its value):

```sh
modprobe msr
for c in 2 3 4 5 6 7; do
  wrmsr -p $c 0xc0011020 0x0004480000000000
  wrmsr -p $c 0xc0011021 $(( ($(rdmsr -p $c -c 0xc0011021) & 0x20) | 0x001c000200000040 ))
  wrmsr -p $c 0xc0011022 0xc000000401570000
  wrmsr -p $c 0xc001102b 0x2000cc10
done
```

Gate checks this through the L2 prefetch counters: on every judge core at startup, on free judge cores
hourly, and in every run.

Cache and bandwidth (resctrl): each judge core gets a group of its own that may fill every L3 way;
the default group, where everything else runs, is confined to part of the ways and 1 GB/s of memory
bandwidth (AMD counts MBA in 1/8 GB/s). Judges share the L3: a few ways per judge make a program's
misses depend on where its pages land, so one program varies by 10% and more between runs. Judge
groups stay uncapped: a cap per judge slows memory-heavy programs and does not keep judges from
slowing each other. For a 16-way L3:

```sh
mount -t resctrl resctrl /sys/fs/resctrl
cd /sys/fs/resctrl
echo 'L3:0=00ff' > schemata
echo 'MB:0=8' > schemata
for c in 2 3 4 5 6 7; do
  mkdir judge$c
  echo $c > judge$c/cpus_list
  echo 'L3:0=ffff' > judge$c/schemata
done
```

The judge cores are the CPUs of the resctrl groups that hold one CPU each; there is no other list.

## Interrupts

`irqaffinity` keeps new IRQs off the judge cores. For a device IRQ that still reaches one (the
check names it), write the other cores to `/proc/irq/<n>/smp_affinity_list` and stop
`irqbalance`.

## k3s

The go-judge container must own the judge cores. Start k3s with the static CPU manager and
reserve the other cores:

```
--kubelet-arg=cpu-manager-policy=static --kubelet-arg=reserved-system-cpus=0-1
```

Changing the policy requires stopping k3s and deleting the kubelet's `cpu_manager_state` file.
The kubelet then gives a Guaranteed pod's integer CPU requests exclusive cores. Reserving every
core except the judge cores makes those the ones it gives.

## Gate

Config:

```yaml
go_judge:
  parallelism: 0
judge:
  mode: strict
```

Chart values: `worker.resctrl` mounts the host's resctrl into the worker. Every container in the
worker pod needs equal requests and limits, so the pod is Guaranteed. go-judge requests exactly the
judge cores:

```yaml
worker:
  strategy: Recreate
  resctrl: true
  resources:
    requests: {cpu: 500m, memory: 2Gi}
    limits: {cpu: 500m, memory: 2Gi}
goJudge:
  resources:
    requests: {cpu: 6, memory: 4Gi}
    limits: {cpu: 6, memory: 4Gi}
```

## Calibration and the correction

Once the other checks pass, the worker calibrates (`backend/pkg/calibration`):

1. A probe on every judge core must count no L2 prefetches.
2. Benchmark programs run one at a time, so the other judge cores are idle. From their counters it
   fits how many cycles an L2 fill from L3 and from DRAM waits on an idle host.
3. The programs run on all judge cores at once; each one's corrected time must repeat within the
   profile's spread, on one core and between cores.

Each solution then runs under `gate-meter` from the judge image, which counts its user-mode cycles,
L2 fill wait, cycles with a fill pending, fills from L3 and DRAM, and L2 prefetches. The cycles with a
fill pending, scaled by how much longer the fills took than idle ones would, are what neighbours
added; the verdict time is CPU time (user + system) minus that, at the fixed frequency. A run may use
twice its time limit before it is killed, since only the corrected time decides TLE. Test details store
each correction next to the time.

## Time limits

Programs slow down differently from one machine to another, so a limit set elsewhere is not carried
over. A build on a strict worker derives every problem's limit from its accepted solutions' runs on
this host, by the problem's time rule, or by accepted ×2, TLE ×1.5 and 100 ms steps when it has none.
The package's own limit stands only when no accepted solution runs, and the build warns that it is not
checked here. Rebuild problems built elsewhere, or before a hardware change, before they judge here.

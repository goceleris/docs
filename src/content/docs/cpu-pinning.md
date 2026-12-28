---
title: CPU pinning
description: How many event loops the Linux engines start, which CPUs they run on, and what that means for your handlers.
group: Operations
order: 6
---

On Linux the `IOUring`, `Epoll` and `Adaptive` engines run event loops, each on a thread pinned to one CPU. `Std` pins nothing.

## How many loops

By default there is one loop for each of the Go runtime's `GOMAXPROCS`, fewer on a host with big and little cores. `Config.Workers` sets another number, of at least 2. This route reports what started:

```go file=cpu-pinning/pinning.go region=loops
```

The default is lower on a host whose CPUs differ in speed, and on `io_uring` when the locked memory limit is too small for every loop. On a host with big and little cores it is at most one loop for each core that is not little. A 12-CPU host with 4 little cores starts 8 loops.

## Which CPUs

Loops are pinned to CPUs the process may use, so `taskset` and a container's CPU set decide where they run.

## Handlers run pinned

A handler that runs on its loop runs on that CPU, and a program it starts inherits the restriction. Start programs from an `Async` route or a new goroutine:

```go file=cpu-pinning/pinning.go region=command
```

## Hosts with big and little cores

On arm64 hosts with two kinds of core, the loops stay off the little ones. A `Workers` above the number of big cores puts more than one loop on some of them.

With many connections, `Epoll` serves fewer plain requests than v1.5.11 on a host like this. Setting `Workers` higher does not bring the rate back. This is the rate against v1.5.11, which used all 12 CPUs of the same host:

| Connections | `Adaptive` | `IOUring` | `Epoll` |
|---|---|---|---|
| 256 | to fill | to fill | to fill |
| 512 | to fill | to fill | to fill |
| 1,024 | to fill | to fill | to fill |

[The measurement](https://github.com/goceleris/probatorium/blob/main/docs/results/plain-get-arm64-main-vs-v1.5.11.md) has every run.

With `Workers` unset, new connections are shared among the loops in proportion to the capacity of each loop's CPU, where the kernel alone would spread them evenly. That does not happen with `Workers` or `ReusePort` set, on a host whose CPUs are alike, or on a host that exports no capacity.

With `Workers` unset, the engine may also leave a loop off a CPU that handles the network card's interrupts, and it logs which CPUs it chose. If an interrupt is handled on a little CPU, or on a big CPU while no busy vector has a loop beside it, the engine logs a warning. Moving the interrupt is a host setting:

```sh
echo 6 | sudo tee /proc/irq/167/smp_affinity_list
```

The numbers 6 and 167 stand for a CPU that runs a loop and the interrupt named in the warning.

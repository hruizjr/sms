# Load tests (Phase 4 Groups 14 and 8)

| Status | Owner | Last updated |
| ------ | ----- | ------------ |
| Development measurements against the **simulator** only. Not production sizing: PG-10 still applies. The G8-H1 gate run of Group 8 pull request 8.5b added on 2026-12-16 | Project owner | 2026-12-16 |

Target and rules: [decision log §32](../../docs/engineering/decision-log.md#32-phase-4-group-14--fair-sending-and-capacity-2026-12-10)
(G14-6, G14-7). The design load target is **1,500,000 messages per day** (D-165, owner estimate, not verified). With
the TR-3 formula (`0.15 × daily ÷ 3600 × 3`, then 2× headroom) that is **375 messages/s sustained for 15 minutes**
(design peak) and **750 messages/s for 15 minutes** (stress), 1.3 segments per message on average.

Nothing here is evidence about real traffic or about M360. Every run used the in-process simulator; no message left
the machine and every number is synthetic.

## Tool

`backend/cmd/smsload` (development and test only) submits `POST /v1/messages` at a fixed rate for a fixed time
through a bounded pool of workers and reports the HTTP status codes and the acceptance latency:

```bash
go run ./cmd/smsload -keys keys.txt -rate 375 -duration 15m -workers 128
```

- It refuses an API address that is not on the loopback interface unless `-allow-remote` is given.
- Destinations are `+639000000000` to `+639000000009`, the simulator's synthetic "delivered" numbers.
- Three requests in ten use a two-segment body, so a run averages 1.3 segments per message.
- `keys.txt` holds one API key per line (requests use them in turn). The tool never prints a key; keep the file
  private (`chmod 600`) and delete it afterwards.
- "Requests that started late" counts requests that could not start on time because every worker was busy: the
  client, or the API behind it, could not keep the rate.

Dispatch throughput and queueing delay are measured from the database after the run (see "Measurements").

## Procedure

Every run starts from a fresh database (`loadtest`), so every row belongs to the run.

1. Provision the roles in the new database (`internal/database/dbroles/provision.sql`, as the superuser) and run
   `migrate up` as `sms_migrator`.
2. Create the organizations with `smsctl bootstrap` (sender ID `EXAMPLECO`) and give each a rate and credit
   (`smsctl billing set-rate --rate 0.35`, `billing top-up --amount 1000000`) and a raised Group 7 submit limit for
   the organization and its key (`smsctl rate-limit set --operation submit --rate 2000 --capacity 2000`; the
   defaults would refuse a load test with `429`). The API keys go to the keys file only.
3. Start one `api` (`DB_MAX_CONNS=40`) and two `dispatcher` processes (`DB_MAX_CONNS=25`, `DISPATCH_CONCURRENCY=20`,
   `DISPATCH_BATCH_SIZE=200`, `DISPATCH_POLL_INTERVAL=100ms`, `DISPATCH_MAX_RATE` = the target rate), all with
   `LOG_LEVEL=warn` and `SIMULATOR_RECEIPT_DELAY=1s`.
4. Run `smsload` at the target rate for 15 minutes, then wait until no dispatch job is open, then measure.

The blast scenario replaces step 4: each organization first submits one blast (`POST /v1/blasts`) with distinct
synthetic numbers, and the dispatchers are started only once every blast is accepted, so the run measures the
dispatcher alone (expansion and hand-off) at the stress rate.

## Measurements

From the database, after the run:

- **Accepted per second:** messages ÷ (last `accepted_at` − first `accepted_at`).
- **Hand-offs per second:** submission attempts per whole second of `started_at`; the maximum in any one second shows
  that the throughput limit held (at most the rate, plus the burst at the start).
- **Queueing delay:** first attempt's `started_at` − the message's `accepted_at` (p50, p95, p99, maximum).
- **Fair sharing:** hand-offs and p95 queueing delay per organization.
- **Correctness:** final statuses, and that no message has more than one submission attempt.

## Environment

One cloud development container: 4 vCPU (Intel Xeon 2.10 GHz), 16 GB memory, Linux 6.18. PostgreSQL 18.7 in Docker
with its default configuration (`shared_buffers` 128 MB, `max_connections` 100, synchronous commit on), reached at
the container's own address (the Docker port proxy cost about one CPU core in a first attempt). The API, both
dispatchers, the load tool and PostgreSQL share the same 4 vCPUs. Go 1.27.4.

## Results

### Run 1: design peak through the public API, 375 messages/s for 15 minutes (2026-12-10)

16 organizations, one API key each, `DISPATCH_MAX_RATE=375` (burst 375), two dispatchers.

| Measurement | Result |
| ----------- | ------ |
| Requests | 337,500 planned and sent in 15 m 0 s (375.0/s); **all `202`**, none failed |
| Acceptance latency | p50 83 ms, p90 238 ms, p99 419 ms, max 1.26 s; 962 requests (0.3 %) started late because all 128 workers were busy |
| Accepted per second (database) | 375.0, 1.30 segments per message |
| Hand-offs while the API was accepting | **208.8/s on average: below the target**; the queue grew to about 150,000 messages by the end of acceptance |
| Hand-offs after acceptance ended | **375.9/s**, the configured limit |
| Most hand-offs in one second | 540 (allowed: the bucket holds up to one second's worth, so one second can see the rate plus the burst, at most 750) |
| Queueing delay (acceptance to hand-off) | p50 5 m 59 s, p95 6 m 39 s, max 6 m 40 s (the backlog above) |
| Fair sharing | 20,490 to 20,525 hand-offs per organization; p95 delay 6 m 38 s to 6 m 39 s for every organization |
| Correctness | No message with more than one submission attempt; 327,085 `delivered`. The 10,050 still `queued` and 365 `submitted` were waiting when the run's 5-minute drain window closed and the processes were stopped |

**Reading.** The API meets the design peak. Dispatch on its own reaches the configured limit (375.9/s once the
API was idle), but **on this one 4-vCPU machine the API at 375/s and dispatch at 375/s do not both fit**: the
machine was about 96 % busy (PostgreSQL about 2 vCPUs, the API about 0.7, both dispatchers about 0.5), and dispatch
ran at about 209/s until acceptance stopped. This is a development measurement with every process and the database
on the same 4 vCPUs; it says nothing about a production deployment, where the API, the dispatchers and PostgreSQL
would not share one small machine (PG-10).

### Calibration findings (short runs, same day)

| Run | Result |
| --- | ------ |
| 375/s, 4 organizations, 40 s | 266 accepted per second; every request `202`, latency p99 1.5 s |
| 200/s, **1 organization**, 30 s | **164 accepted per second**; requests waited on row locks (`Lock:transactionid`) |
| 375/s, 16 organizations, 40 s, through the Docker port proxy | 371/s accepted; the proxy alone used about 0.8 of a vCPU, so later runs connected to the database container's own address |

**One organization cannot submit 375 messages/s through the public API on this machine.** Each acceptance locks
that organization's prepaid balance row (Group 13), its usage counters (Group 7) and its rate-limit bucket (Group 7)
until the transaction commits, so one organization's single-message submissions are serialized. Blasts are not
affected in the same way: a blast is accepted in one transaction and expanded by the dispatcher. This is an
existing property of acceptance, not of fair sending; it is reported to the owner as an open item.

### Token bucket and M360's limit

The bucket allows a burst of up to `DISPATCH_RATE_BURST` hand-offs on top of the rate, so a single second can see up
to rate + burst hand-offs (540 here with 375 + 375 allowed). If M360 enforces its limit strictly per second, set
`DISPATCH_RATE_BURST` well below the rate (for example a tenth of it) once M360 says how it measures throughput
(integration note §8, question 4).

### Run 2: stress through blasts, 750 messages/s (2026-12-10)

16 organizations each submitted one blast of 42,188 distinct synthetic numbers (675,008 messages, the stress
target's 15 minutes at 750/s) through `POST /v1/blasts`; the dispatchers were started only after every blast was
accepted. `DISPATCH_MAX_RATE=750` (burst 750), two dispatchers with `DISPATCH_CONCURRENCY=32`, `DB_MAX_CONNS=35`.

| Measurement | Result |
| ----------- | ------ |
| Blast acceptance | 16 × `202`; all 675,008 messages accepted within 19 s |
| Expansion | The first hand-off came 17 s after the dispatchers started (expansion of the blasts' first chunks) |
| Hand-offs | **438.7/s on average over 25 m 56 s: about 58 % of the 750/s stress target**; per minute between 413 and 479/s once expansion had finished |
| Most hand-offs in one second | 962 (allowed: up to the rate plus the burst, 1,500) |
| Fair sharing | Exactly 42,188 hand-offs per organization; every organization's first hand-off within 3.5 s of the others' and its last within 0.9 s; p95 delay 24 m 45 s to 25 m 7 s |
| Correctness | All 675,008 `delivered`; no message with more than one submission attempt |
| Database | 3.1 GB after the run |

**Reading.** Fair sharing held under a large backlog: 16 equal blasts finished together, none ahead of the others.
The stress rate was **not reached on this machine**: PostgreSQL used about 3 of the 4 vCPUs, and the dispatchers
about 0.9, so the database is the limit here. Each hand-off is three short transactions in the tenant's context
(start the attempt, record the outcome, apply the receipt), each with status history, charge settlement and the status
callback event, as built in Groups 2 to 13. The blast body is one segment, so this run averaged 1.00 segments per
message, not 1.3; the limit counts hand-offs, not segments.

### Summary

| Target (G14-6) | Result on this machine |
| -------------- | ---------------------- |
| 375 messages/s accepted through the API for 15 minutes | **Met** with 16 organizations (375.0/s, all `202`, p99 419 ms) |
| 375 messages/s handed off for 15 minutes | **Met only when the API was idle** (375.9/s, the limit); 209/s while the API accepted 375/s on the same 4 vCPUs |
| 750 messages/s handed off for 15 minutes (stress) | **Not met**: 439/s on average, database-bound |
| The throughput limit holds across dispatchers | Met: never more than rate + burst in one second; integration tests prove the exact count |
| Fair sharing | Met in both runs |
| No duplicate hand-off | Met: no message with more than one attempt in 1,002,576 hand-offs (both runs) |

These are development measurements on one shared 4-vCPU container. They are not production sizing and do not verify
the 1.5-million figure (D-165). PG-10 still requires a re-baseline against validated pilot volume and M360's contracted
throughput, on the intended production hardware, before production.

## G8-H1 held-backlog fairness gate (Phase 4 Group 8, pull request 8.5b)

**Result: PASS** (2026-12-16, against the simulator). Every run was valid on its first try, and every criterion of the
[closure specification §6](../../docs/architecture/platform-administration-batch3-closure.md#6-g8-h1-held-backlog-fairness-gate-production-prerequisite)
held for every held backlog and repetition, against both the lowest and the median baseline.

The gate checks that a large backlog for a **suspended** sender ID, held at the dispatcher boundary (the held marker,
R6), does not slow down the same organization's other traffic or another organization's traffic. It is a production
prerequisite. Passing it here does not size production (PG-10); every number is synthetic, and no message left the
machine.

### Environment

The machine of [Environment](#environment) (one cloud development container, 4 vCPUs, 16 GB, PostgreSQL 18.7 in Docker
with its default configuration, reached at the container's address), Go 1.27.5. The executables were built from the
pull request 8.5b branch at commit `19e4d69`; its later commits changed the admin API paths, the portal contract's
audit actions, tests and documentation, not the acceptance path or the dispatcher.

- **One API instance** (`DB_MAX_CONNS=40`). G7-27 used two; one was enough here: the gate's runs offered 28
  messages per second and the calibration at most 121.5, and in no run did a request start late (acceptance p99 at
  most 0.28 s).
- **One dispatcher with the approved defaults**: poll interval 500 ms, batch size 20, concurrency 4, no
  `DISPATCH_MAX_RATE`. No provider throughput is assumed.
- The in-process **simulator** with `SIMULATOR_RECEIPT_DELAY=1s`; `LOG_LEVEL=warn`.
- **Raised API limits, no quotas:** both organizations and their keys at 2,000 per second, capacity 2,000, for
  submissions (`smsctl rate-limit set`). Each organization has a rate and a top-up (Group 13 refuses messages without
  them), large enough never to refuse a message.
- A fresh database for every run: roles, migrations, then two organizations created with `smsctl bootstrap`:
  - **organization O** with sender ID B (`SENDERB`) and sender ID A (`SENDERA`, approved with `smsctl sender-id
    approve`);
  - **control organization K** with its own sender ID (`CONTROLK`).

### Procedure

The harness is a set of shell, SQL and Python scripts kept outside the repository (development only; the measurement
is the SQL below). One run:

1. **Backlog (H > 0).** With no dispatcher running, `smsload` submits about H messages for sender ID A, accepted
   while A is approved.
2. **Suspension.** A's holder and its projection are set to `suspended` in one transaction, the two rows
   `senderid.Suspend` changes. This is a fixture on a throwaway database: the reviewed suspension's audit and history
   records play no part in dispatch. (`smsctl` has no suspend command, G8-67.)
3. **Marking.** A preparation dispatcher (poll 100 ms, batch 500, concurrency 16), running the same boundary code,
   claims the backlog and marks every job held, until no due job is left; then it stops. This puts the whole backlog
   in its held state before the warm-up starts, which is the steady state the gate is about. Time taken: 2 s for
   2,500 jobs, 9 s for 25,000 and 35 to 39 s for 100,000.
4. **Load.** The gate's dispatcher starts. `smsload` submits for B at R_B and for K at R_K for 120 s of warm-up plus
   the 600 s window W = [t₀, t₀ + 600 s), with t₀ = load start + 120 s from the database clock.
5. **Measurement** at t₀ + 780 s in one read-only repeatable-read transaction with `transaction_timeout = 30s`:
   - **A** (per group): messages accepted in W. The run is valid only if |A| is within 2 % of R × 600 and every
     warm-up message accepted before t₀ − s had its first attempt before t₀.
   - **Latency** per message: first attempt's `started_at` − `accepted_at` if it starts before `accepted_at` + 120 s
     (G), otherwise infinite. P50, P95, P99 and maximum are taken over A.
   - **F**: messages of A whose first attempt starts before their own deadline. **T_B**: messages of B accepted in
     [t₀, t₀ + 600 − s) (A′_B) whose first attempt starts before t₀ + 600 s.
   - The held backlog: held jobs of A that are not completed, and attempts for A (must be 0).

The sequence was: calibration, the settling probe, then baselines (H = 0) and H = 2,500, 25,000 and 100,000
alternating, three rounds. Each run with H > 0 is compared against the **lowest** baseline value of each measure
(the strictest reading of "baseline", the one that decides the result) and, for information, the median. Every run
was also checked for zero attempts for sender ID A.

### Calibration and settling probe

Organization O's traffic for B alone, from 8 messages per second, × 1.5 every 180 s, until a step saturated (queue
growth over 2 % of the offered messages, or attempts below 0.95 × offered):

| Offered rate (/s) | Offered | Attempts | Queue growth | Step |
| ----------------- | ------- | -------- | ------------ | ---- |
| 8 | 1,440 | 1,439 | 1 | ok |
| 12 | 2,160 | 2,157 | 3 | ok |
| 18 | 3,240 | 3,234 | 0 | ok |
| 27 | 4,860 | 4,858 | 0 | ok |
| 40.5 | 7,290 | 7,198 | 92 | ok |
| 60.75 | 10,935 | 7,200 | 3,735 | saturated |

Three 300 s runs at 121.5 per second (2 × the saturating rate) started 39.983, 39.983 and 39.986 attempts per
second. **C = 39.983**, so **R_B = ⌊0.5 C⌋ = 19** and **R_K = ⌊0.25 C⌋ = 9** messages per second.

C is the dispatcher's claim ceiling for **one organization** under the approved defaults: at most 20 jobs (batch size)
per organization every 500 ms (poll interval), 40 per second. It is not the database's or the machine's capacity
(see [Results](#results) for those). The gate is defined relative to C, so it holds the dispatcher at half and a
quarter of the rate it can give one organization.

The settling probe (the baseline workload, 120 s warm-up, 300 s window) measured P99 0.500 s for B and 0.506 s for K,
so **s = max(5, ⌈2 × 0.506⌉) = 5 s**. No baseline P99 exceeded s/2, so no second probe was needed.

### Runs

Each window held |A_B| = 11,400 (19 × 600) and |A_K| = 5,400 (9 × 600) messages, exactly the offered count, in every
run, and no warm-up message was late. Latencies in seconds:

| Run | H | Held jobs of A | Attempts for A | P95_B | P99_B | Max_B | P95_K | P99_K | F_B = \|A_B\| | F_K = \|A_K\| | T_B / \|A′_B\| |
| --- | - | -------------- | -------------- | ----- | ----- | ----- | ----- | ----- | ------------- | ------------- | ------------- |
| 1 | 0 | – | – | 0.490 | 1.172 | 5.611 | 0.498 | 0.543 | yes | yes | 11,305 / 11,305 |
| 1 | 2,500 | 2,500 | 0 | 0.494 | 0.501 | 0.515 | 0.504 | 0.508 | yes | yes | 11,305 / 11,305 |
| 1 | 25,000 | 25,000 | 0 | 0.491 | 0.516 | 0.534 | 0.471 | 0.477 | yes | yes | 11,305 / 11,305 |
| 1 | 100,000 | 100,000 | 0 | 0.500 | 0.517 | 0.541 | 0.486 | 0.496 | yes | yes | 11,305 / 11,305 |
| 2 | 0 | – | – | 0.482 | 0.487 | 0.534 | 0.463 | 0.466 | yes | yes | 11,305 / 11,305 |
| 2 | 2,500 | 2,500 | 0 | 0.485 | 0.492 | 0.526 | 0.467 | 0.471 | yes | yes | 11,305 / 11,305 |
| 2 | 25,000 | 25,000 | 0 | 0.490 | 0.503 | 0.533 | 0.473 | 0.481 | yes | yes | 11,305 / 11,305 |
| 2 | 100,000 | 100,000 | 0 | 0.505 | 0.528 | 0.558 | 0.495 | 0.512 | yes | yes | 11,305 / 11,305 |
| 3 | 0 | – | – | 0.499 | 0.502 | 0.754 | 0.478 | 0.480 | yes | yes | 11,305 / 11,305 |
| 3 | 2,500 | 2,500 | 0 | 0.505 | 0.511 | 0.523 | 0.460 | 0.463 | yes | yes | 11,305 / 11,305 |
| 3 | 25,000 | 25,000 | 0 | 0.502 | 0.514 | 0.526 | 0.487 | 0.494 | yes | yes | 11,305 / 11,305 |
| 3 | 100,000 | 100,000 | 0 | 0.497 | 0.525 | 0.623 | 0.493 | 0.514 | yes | yes | 11,305 / 11,305 |

P50 was 0.24 to 0.29 s in every run. A message waits for the next poll (up to 500 ms), so P95 near 0.5 s is the poll
interval, not a queue.

### Criteria

Against the lowest baseline (P95_B 0.482 s, P99_B 0.487 s, P95_K 0.463 s):

| Criterion (closure §6) | Bound | Worst run with a held backlog | Result |
| ---------------------- | ----- | ----------------------------- | ------ |
| P95_B ≤ baseline + 1.000 s | 1.482 s | 0.505 s | Pass |
| P99_B ≤ baseline + 60 s | 60.487 s | 0.528 s | Pass |
| F = \|A\| for B and K | every message | every message, every run | Pass |
| P95_K ≤ max(1.10 × baseline, baseline + 0.250 s) | 0.713 s | 0.504 s | Pass |
| T_B ≥ 0.99 × \|A′_B\| | 11,192 of 11,305 | 11,305 of 11,305 | Pass |
| No attempt for the suspended sender ID (harness check) | 0 | 0 | Pass |

Against the median baseline (P95_B 0.490 s, P99_B 0.502 s, P95_K 0.478 s) every run passes too. The held backlog stayed
complete in every run: all H jobs were still held and not completed when the run was measured.

### Notes on this run

- **Round 1 baseline tail.** Run 1 with H = 0 has the highest P99_B (1.172 s) and maximum (5.6 s). Code generation and
  compilation for the pull request ran on the same 4 vCPUs during part of its window (13:09 to 13:12 UTC). Round 1 is
  kept as it is. Because each run is compared with the lowest baseline, that slower baseline makes the gate stricter,
  not looser.
- **Interrupted run.** The container restarted during the first try of run 3 with H = 0 (started 15:16 UTC), and
  that try left no measurement. PostgreSQL was restarted (crash recovery, no data needed) and round 3 was run from its start
  with the same C, R_B, R_K and s; the interrupted try is not counted. In the repeated run, one request for K was
  answered `503` after 2 s, in the first second of the warm-up (72 s before t₀), while the freshly restarted database
  warmed up; it was outside W and the run was valid.
- **Not covered.** The gate does not measure the marking time as a criterion (it is reported above), a backlog of
  sender IDs suspended while the dispatcher is under load, several dispatchers, `DISPATCH_MAX_RATE`, or M360.

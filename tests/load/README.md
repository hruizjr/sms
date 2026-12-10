# Load tests (Phase 4 Group 14)

| Status | Owner | Last updated |
| ------ | ----- | ------------ |
| Development measurements against the **simulator** only. Not production sizing: PG-10 still applies | Project owner | 2026-12-10 |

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



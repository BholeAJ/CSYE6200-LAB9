# Lab 9 — Multi-threading with Go

A banking simulation that demonstrates Go's concurrency model: goroutines, channels,
`sync.Mutex` and `sync.WaitGroup`. The program models a customer account that several
transactions try to touch at the same time, first showing how that corrupts the balance
and then fixing it two different ways.

Output :

<img width="1187" height="812" alt="01Screenshot 2026-12-11 232852" src="https://github.com/user-attachments/assets/2ac542a5-59c4-4ed4-897c-fa345e360377" />

<img width="1225" height="776" alt="02Screenshot 2026-12-11 232824" src="https://github.com/user-attachments/assets/eb5a8f72-ac8d-4d18-b1e3-7157da5a95fe" />

<img width="1156" height="851" alt="03Screenshot 2026-12-11 232756" src="https://github.com/user-attachments/assets/1031ad61-0cdf-4864-887f-b4c7a5d81ed2" />

<img width="1062" height="856" alt="04Screenshot 2026-12-11 232729" src="https://github.com/user-attachments/assets/218e89af-2df4-4425-9c5a-1d99e02ca85e" />

<img width="717" height="902" alt="05Screenshot 2026-12-11 232658" src="https://github.com/user-attachments/assets/027c1d52-8880-4973-9680-e75fb7af879c" />

<img width="1027" height="707" alt="06Screenshot 2026-12-11 232547" src="https://github.com/user-attachments/assets/b13a92de-87b8-4627-a677-8e0bda49ed69" />


## Repository contents

```
go-multithreading-lab/
├── bank.go              complete source for every part of the lab
├── README.md            this file
└── Screenshot/
    ├── 01_race_condition.png                      Part 4 — incorrect balance
    ├── 02_mutex_correct.png                       Part 6 — goroutines + mutex
    ├── 03_channel_results.png                     Part 5 — channel processor
    ├── 04_bonus_deposit_and_third_transaction.png Part 7 — bonus
    ├── 05_race_detector.png                       go run -race, 2 data races
    └── 06_sequential_baseline.png                 Part 3 — sequential baseline
```

## Running it

```bash
go version            # verify the install
go run bank.go        # run every part in order
go run bank.go 4      # run one part only: 3, 4, 5, 6 or 7
go run -race bank.go 4   # run Part 4 under the race detector
```

## What each part does

| Part | Topic | Key idea |
|------|-------|----------|
| 3 | Basic Go functions | `withdraw(amount int, source string)` called one call at a time, no concurrency |
| 4 | Goroutines | the same two withdrawals launched with `go` and **no** synchronization |
| 5 | Channels | transactions sent on a channel, one processor goroutine owns the ledger |
| 6 | `sync.Mutex` + `sync.WaitGroup` | the critical section is locked, `main` waits properly |
| 7 | Bonus | `deposit()` as a goroutine plus a third transaction type (Online Purchase) |

### Shared state

```go
type Transaction struct {
    Amount     int    // always positive; Kind decides the direction
    Source     string // "ATM Withdrawal", "Phone Transfer", ...
    CustomerID string
    Kind       string // "withdraw" or "deposit"
}

var (
    customerBalance int
    bankBalance     int        // the bank's vault / ledger side of each entry
    mu              sync.Mutex // guards customerBalance and bankBalance
)
```

Every withdrawal is a double entry: the customer is debited and the bank vault is
credited by the same amount, so the two sides always reconcile.

---

## Part 3 — Sequential baseline

Starting from $1000, a $700 Phone Transfer is approved ($300 left) and the $500 ATM
Withdrawal is then correctly declined. Nothing surprising here — this is the behaviour
the concurrent versions have to reproduce.

## Part 4 — Goroutines with no synchronization (the race condition)

```
Final customer balance: $-200   (expected $300)
```

The withdrawal function reads the balance, pauses, then writes it back:

```go
if customerBalance >= amount {      // READ
    time.Sleep(10 * time.Millisecond)
    customerBalance -= amount       // WRITE, based on a value that is now stale
    ...
}
```

Both goroutines ran `if customerBalance >= amount` while the balance was still $1000, so
**both passed the funds check**. By the time either one subtracted, the decision it was
acting on was out of date, and the account was overdrawn by $200 — money the bank would
never get back.

Re-running the program gives different answers ($-200, $300, $500) depending on how the
scheduler interleaves the two goroutines. That non-reproducibility is the signature of a
data race.

Part 4 also uses `time.Sleep(500 * time.Millisecond)` to wait for the goroutines, which
is a guess: too short and `main` prints before the work finishes, too long and the
program is needlessly slow. Part 6 replaces it with a `WaitGroup`.

## Race detector

```bash
go run -race bank.go 4
```

The detector confirms it directly, reporting **2 data races** on `customerBalance`: a
write in one goroutine against a previous read in the other, and a read against a
previous write. It prints the exact source lines of the unsynchronized read-modify-write
and the program exits with status 66.

## Part 5 — Channels (double-entry ledger)


The goroutines never touch the balances at all. They send a `Transaction` onto
`txChannel`, and a single `transactionProcessor` goroutine owns the ledger and applies
every update:

```go
func transactionProcessor(ch <-chan Transaction, done chan<- bool) {
    for tx := range ch {
        // only this goroutine ever writes, so no lock is needed
        customerBalance -= tx.Amount
        bankBalance     += tx.Amount
        ...
    }
    done <- true
}
```

Because only one goroutine ever writes, no lock is needed — the channel serializes the
work. This is Go's "share memory by communicating" idea, and it mirrors how a real
payments system funnels every entry through one ledger service.

Two details that matter:

- `close(txChannel)` is what ends the processor's `for ... range` loop.
- The processor signals a `done` channel so `main` doesn't exit while entries are still
  in flight.

Starting from $2000, the four transactions (−700, −500, −200, +1500) post in the order
sent and finish at **$2100** with the bank vault at **$4900** — every dollar accounted
for on both sides.

## Part 6 — `sync.Mutex` + `sync.WaitGroup`


Same two transactions as Part 4, same 10 ms pause, but the critical section is locked:

```go
func withdrawSafe(wg *sync.WaitGroup, amount int, source string) {
    defer wg.Done()
    mu.Lock()
    defer mu.Unlock()   // released even on an early return
    ...
}
```

```
[ATM Withdrawal]  Approved.  Customer balance: $500
[Phone Transfer]  DECLINED - insufficient funds (balance $500)
Final customer balance: $500
```

The check and the update now happen as one atomic operation, so the second goroutine
sees the balance the first one actually left behind. The account never goes negative,
and `go run -race` reports no races.

`sync.WaitGroup` fixes the other half of the problem: `wg.Add(2)` / `defer wg.Done()` /
`wg.Wait()` blocks for exactly as long as the goroutines take, replacing the `time.Sleep`
guess from Part 4.

## Part 7 — Bonus: `deposit()` goroutine and a third transaction

Four goroutines under the same mutex — Phone Transfer (−700), ATM Withdrawal (−500),
Online Purchase (−200) and a Salary Deposit (+1500) through `deposit()`. Starting at
$2000 the final balance is **$2100** no matter which order they are scheduled in, even
though the printed sequence changes from run to run.

---

## Observation: with and without the mutex

Without the mutex the program is wrong **and** unpredictable. Two goroutines read the
same $1000, both approve, and the account ends up at $-200, $300 or $500 depending on
the scheduler. The race detector flags two races on the shared variable.

With the mutex the account never goes negative and the arithmetic always adds up.

The subtlety worth noting: **the mutex does not make the program deterministic.** Which
transaction wins still depends on scheduling — one run approves the ATM withdrawal and
ends at $500, another approves the Phone Transfer and ends at $300. Both results are
correct, because in each case exactly one withdrawal is approved and the balance matches
the transactions that posted. A lock does not pick a winner; it guarantees that *every
possible interleaving* produces a valid ledger.

Part 7 shows the stronger version of the same property: when every transaction has
sufficient funds, the final balance is invariant ($2000 − 700 − 500 − 200 + 1500 = $2100)
regardless of order, even though the output lines appear in a different sequence each run.

Channels and mutexes solve the same problem from opposite directions. A mutex lets many
goroutines share one variable and takes turns writing to it. A channel gives the
variable to a single owner and has everyone else send it messages. For a ledger the
channel approach is the closer fit to how real systems are built, which is why Part 5
needs no lock at all.

## Reference links

- Go documentation: https://go.dev/doc/
- Goroutines: https://go.dev/tour/concurrency/1
- `sync` package: https://pkg.go.dev/sync
- Race detector: https://go.dev/doc/articles/race_detector

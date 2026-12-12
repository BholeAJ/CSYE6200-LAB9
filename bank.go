// bank.go — Lab 9: Multi-threading with Go
//
// A banking simulation that demonstrates Go's concurrency model:
//
//	Part 3 : plain sequential functions (no concurrency)
//	Part 4 : goroutines with NO synchronization  -> race condition
//	Part 5 : channels + a single transaction processor (double-entry ledger)
//	Part 6 : goroutines + sync.Mutex + sync.WaitGroup -> correct balance
//	Part 7 : bonus — deposit() goroutine and a third transaction type
//
// Usage:
//
//	go run bank.go            run every part
//	go run bank.go 4          run only part 4
//	go run -race bank.go 4    run part 4 under the race detector
package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Shared state
// ---------------------------------------------------------------------------

// Transaction is the message that travels on the channel in Part 5.
type Transaction struct {
	Amount     int    // always positive; Kind decides the direction
	Source     string // "ATM Withdrawal", "Phone Transfer", ...
	CustomerID string
	Kind       string // "withdraw" or "deposit"
}

var (
	customerBalance int        // the customer's account
	bankBalance     int        // the bank's vault / ledger side of each entry
	mu              sync.Mutex // guards customerBalance and bankBalance
)

func banner(title string) {
	fmt.Println()
	fmt.Println(strings.Repeat("=", 58))
	fmt.Printf("  %s\n", title)
	fmt.Println(strings.Repeat("=", 58))
}

// reset puts the simulation back to a known starting point so each part
// can be run on its own and still produce comparable numbers.
func reset(customer, bank int) {
	customerBalance = customer
	bankBalance = bank
	fmt.Printf("Starting customer balance: $%d | Bank vault: $%d\n\n", customer, bank)
}

// ---------------------------------------------------------------------------
// Part 3 — basic functions, no concurrency
// ---------------------------------------------------------------------------

func withdraw(amount int, source string) {
	fmt.Printf("[%s] Requesting withdrawal of $%d\n", source, amount)

	if customerBalance >= amount {
		customerBalance -= amount
		bankBalance += amount
		fmt.Printf("[%s] Approved. Customer balance: $%d\n", source, customerBalance)
	} else {
		fmt.Printf("[%s] DECLINED - insufficient funds (balance $%d)\n", source, customerBalance)
	}
}

func part3() {
	banner("PART 3 - Sequential withdrawals (no concurrency)")
	reset(1000, 5000)

	withdraw(700, "Phone Transfer")
	withdraw(500, "ATM Withdrawal")

	fmt.Printf("\nFinal customer balance: $%d  <- correct, one call at a time\n", customerBalance)
}

// ---------------------------------------------------------------------------
// Part 4 — goroutines with no synchronization: the race condition
// ---------------------------------------------------------------------------

// withdrawNoLock deliberately reads the balance, pauses, then writes it back.
// Both goroutines read $1000 before either one subtracts, so both "approve"
// and the account is driven negative.
func withdrawNoLock(amount int, source string) {
	fmt.Printf("[%s] Requesting withdrawal of $%d\n", source, amount)

	if customerBalance >= amount { // READ
		time.Sleep(10 * time.Millisecond) // context switch window
		customerBalance -= amount         // WRITE (stale value)
		fmt.Printf("[%s] Approved. Customer balance: $%d\n", source, customerBalance)
	} else {
		fmt.Printf("[%s] DECLINED - insufficient funds (balance $%d)\n", source, customerBalance)
	}
}

func part4() {
	banner("PART 4 - Concurrent withdrawals WITHOUT a mutex (race condition)")
	reset(1000, 5000)

	go withdrawNoLock(700, "Phone Transfer")
	go withdrawNoLock(500, "ATM Withdrawal")

	time.Sleep(500 * time.Millisecond) // crude wait: no WaitGroup yet

	fmt.Printf("\nFinal customer balance: $%d  (expected $300)\n", customerBalance)
	fmt.Println("^ WRONG: both goroutines read the same $1000 before either subtracted,")
	fmt.Println("  so the account was overdrawn. Re-run it - the number keeps changing.")
}

// ---------------------------------------------------------------------------
// Part 5 — channels: one processor owns the ledger
// ---------------------------------------------------------------------------

// transactionProcessor is the only goroutine that touches the balances, so the
// updates are serialized by the channel itself — exactly how a real ledger
// service centralizes double-entry writes.
func transactionProcessor(ch <-chan Transaction, done chan<- bool) {
	for tx := range ch {
		fmt.Printf("[Processor] %s $%d from customer %s\n", tx.Source, tx.Amount, tx.CustomerID)

		if tx.Kind == "deposit" {
			customerBalance += tx.Amount // credit customer
			bankBalance -= tx.Amount     // debit the vault
			fmt.Printf("[Processor]   posted. Customer: $%d | Bank vault: $%d\n",
				customerBalance, bankBalance)
			continue
		}

		if customerBalance >= tx.Amount {
			customerBalance -= tx.Amount // debit customer
			bankBalance += tx.Amount     // credit the vault
			fmt.Printf("[Processor]   posted. Customer: $%d | Bank vault: $%d\n",
				customerBalance, bankBalance)
		} else {
			fmt.Printf("[Processor]   DECLINED - insufficient funds\n")
		}
	}
	done <- true
}

func part5() {
	banner("PART 5 - Channel-moderated transactions (double-entry ledger)")
	reset(2000, 5000)

	txChannel := make(chan Transaction)
	done := make(chan bool)

	go transactionProcessor(txChannel, done)

	txChannel <- Transaction{700, "Phone Transfer", "C-1001", "withdraw"}
	txChannel <- Transaction{500, "ATM Withdrawal", "C-1001", "withdraw"}
	txChannel <- Transaction{200, "Online Purchase", "C-1001", "withdraw"}
	txChannel <- Transaction{1500, "Salary Deposit", "C-1001", "deposit"}

	close(txChannel) // tells the processor no more work is coming
	<-done           // wait for it to drain the channel

	fmt.Printf("\nFinal customer balance: $%d | Bank vault: $%d  <- books balance\n",
		customerBalance, bankBalance)
}

// ---------------------------------------------------------------------------
// Part 6 — mutex + WaitGroup: concurrency done safely
// ---------------------------------------------------------------------------

func withdrawSafe(wg *sync.WaitGroup, amount int, source string) {
	defer wg.Done()

	mu.Lock()         // only one goroutine inside at a time
	defer mu.Unlock() // released even if we return early

	fmt.Printf("[%s] Requesting withdrawal of $%d\n", source, amount)
	time.Sleep(10 * time.Millisecond) // same pause as Part 4 — now harmless

	if customerBalance >= amount {
		customerBalance -= amount
		bankBalance += amount
		fmt.Printf("[%s] Approved. Customer balance: $%d\n", source, customerBalance)
	} else {
		fmt.Printf("[%s] DECLINED - insufficient funds (balance $%d)\n", source, customerBalance)
	}
}

func part6() {
	banner("PART 6 - Concurrent withdrawals WITH sync.Mutex + sync.WaitGroup")
	reset(1000, 5000)

	var wg sync.WaitGroup
	wg.Add(2)

	go withdrawSafe(&wg, 700, "Phone Transfer")
	go withdrawSafe(&wg, 500, "ATM Withdrawal")

	wg.Wait() // block until both goroutines call Done()

	fmt.Printf("\nFinal customer balance: $%d  <- CORRECT, the account never goes negative\n",
		customerBalance)
}

// ---------------------------------------------------------------------------
// Part 7 — bonus: deposit() goroutine + a third transaction
// ---------------------------------------------------------------------------

func deposit(wg *sync.WaitGroup, amount int, source string) {
	defer wg.Done()

	mu.Lock()
	defer mu.Unlock()

	fmt.Printf("[%s] Depositing $%d\n", source, amount)
	time.Sleep(10 * time.Millisecond)

	customerBalance += amount
	bankBalance -= amount
	fmt.Printf("[%s] Posted. Customer balance: $%d\n", source, customerBalance)
}

func part7() {
	banner("PART 7 (BONUS) - deposit() goroutine + a third transaction")
	reset(2000, 5000)

	var wg sync.WaitGroup
	wg.Add(4)

	go withdrawSafe(&wg, 700, "Phone Transfer")
	go withdrawSafe(&wg, 500, "ATM Withdrawal")
	go withdrawSafe(&wg, 200, "Online Purchase") // third transaction type
	go deposit(&wg, 1500, "Salary Deposit")      // deposit via goroutine

	wg.Wait()

	fmt.Printf("\nFinal customer balance: $%d | Bank vault: $%d\n", customerBalance, bankBalance)
	fmt.Println("Expected: $2000 - 700 - 500 - 200 + 1500 = $2100 in any ordering")
}

// ---------------------------------------------------------------------------

func main() {
	fmt.Println(strings.Repeat("#", 58))
	fmt.Println("#  Lab 9 - Multi-threading with Go: Banking Simulation    #")
	fmt.Println(strings.Repeat("#", 58))

	part := "all"
	if len(os.Args) > 1 {
		part = os.Args[1]
	}

	switch part {
	case "3":
		part3()
	case "4":
		part4()
	case "5":
		part5()
	case "6":
		part6()
	case "7":
		part7()
	default:
		part3()
		part4()
		part5()
		part6()
		part7()
	}

	fmt.Println()
}

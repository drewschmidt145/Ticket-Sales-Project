# Proposal: Use Go for the Ticket Sales Rush

**Scenario and recommendation:** A theater sells a limited number of seats online, and when a popular show opens, many customers try to buy at the same moment. The system must never sell a seat twice, even in a rush. **I recommend Go.**

## Why I investigated Go

I compared Rust, Go, and Swift. The hardest need in this project is handling many purchases at once while keeping one correct seat count. Go is built for that, and it is the easiest of the three to learn, which mattered because I had limited time to test it properly. I only tested Go. What I say about Rust and Swift comes from reading.

## What Go is

Go is a small, simple language made at Google for server software. Starting a task that runs alongside others takes one keyword, and testing tools come with the language.

## What I tested

I wrote a seat-selling program where every customer request runs at the same time and all of them share one seat count. I ran two experiments on my MacBook Air:

1. **Correctness under a rush.** I ran the scenario's sample table, invalid quantities, and rushes of 200 to 1,000 simultaneous customers, repeated 100 times each.
2. **Tracking and timing.** I timed rushes of 200 to 10,000 customers and added live counters I could read while a rush was running.

## What I learned

**What worked:** Across about 900 rushes, the seat counts were correct every time. No seats were oversold, and the sample table matched exactly, including rejecting 3 seats when only 2 remained. A rush of 10,000 customers took about 3.4 thousandths of a second.

**What surprised me:** Go does not force you to protect the seat count. When I removed the lock and forced a pause between checking and buying, the rules broke in 20 of 20 runs. Go's race detector flagged the problem, but the compiler did not. Before I forced that pause, the broken version gave correct totals, so correct output alone did not prove the code was safe. The race detector also made rushes about 8 times slower, so it's for testing only.

**What I did not test:** a real website, a database, payments, other ways to protect the seat count, whether the broken version fails without the forced pause, and Rust or Swift.

## Recommendation

Use Go. Compared with what I read, Rust's compiler refuses code that shares data unsafely, which is the project's biggest risk, but it is the hardest to learn. Swift handles simultaneous work well, but its best tools are for Apple devices, which this project doesn't need. Go gives the most direct path to a working, testable system.

**How sure I am:** [your level, e.g. fairly confident for the seat counting, less sure for a full system.]

**Biggest risk:** Go trusts the programmer. A teammate could write unsafe code that passes ordinary tests. **What I would do:** run the race detector on every change and have someone review any code that touches the seat count. If the team keeps making that mistake, Rust becomes worth its extra difficulty.

**Next steps:** run the tests on more than one computer, try a version that sends requests through a single "owner" task, and test it behind a real web server and database.

## What it was like

[Your honest take: did you like Go? What was easy or frustrating? Example prompts: the short code, the repeated error checks, getting the race detector working.] One thing I enjoyed: a broken program printed the right answer until I forced bad timing, and Go's tools still caught it.

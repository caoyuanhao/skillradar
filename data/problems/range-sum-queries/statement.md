A ledger records **n** daily balance changes. Auditors send **q** questions of the form "what is the total change from day l to day r, inclusive?"

### Input
The first line has n and q. The second line has the n changes a₁ … aₙ. Each of the next q lines has l and r (1 ≤ l ≤ r ≤ n).

### Output
For each question, its answer on its own line.

### Constraints
- 1 ≤ n, q ≤ 200 000
- |aᵢ| ≤ 10⁹ (totals need 64-bit integers)

A build pipeline has **n** steps numbered 1 … n and **m** rules "a b": step a must run before step b. Rules may repeat.

Print an order that runs every step once and respects every rule. If several orders work, print the lexicographically smallest one (compare step numbers left to right). If no order works, print `IMPOSSIBLE`.

### Input
The first line has n and m. Each of the next m lines has a rule a b (a ≠ b).

### Output
The order as n space-separated numbers, or `IMPOSSIBLE`.

### Constraints
- 1 ≤ n ≤ 200 000, 0 ≤ m ≤ 200 000

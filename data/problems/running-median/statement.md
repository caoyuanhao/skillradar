A dashboard receives **n** latency measurements one at a time. After each measurement it shows the *lower median* of everything received so far: with k values sorted ascending, the value at position ⌊(k − 1) / 2⌋ (0-based).

Print what the dashboard shows after each measurement.

### Input
The first line has n. The second line has the measurements in arrival order.

### Output
n lines: the lower median after each measurement.

### Constraints
- 1 ≤ n ≤ 200 000
- −10⁹ ≤ each measurement ≤ 10⁹

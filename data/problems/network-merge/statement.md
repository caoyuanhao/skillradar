A company has **n** office networks, numbered 1 … n, initially all separate. It processes **q** operations:

- `U a b` — link networks a and b (linking already-connected networks changes nothing);
- `Q a b` — print `YES` if a and b are connected, `NO` otherwise;
- `C` — print the current number of separate groups.

### Input
The first line has n and q. Each of the next q lines has one operation.

### Output
One line for each `Q` and `C` operation.

### Constraints
- 1 ≤ n, q ≤ 200 000
- At least one operation is `Q` or `C`.

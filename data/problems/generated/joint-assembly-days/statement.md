The school timetable office books the big hall for its clubs. Club i has a fixed rhythm: it uses the hall every **p_i** days, on days p_i, 2·p_i, 3·p_i, and so on. Days are numbered from 1.

The principal wants to hold a **joint assembly** on every day when *all* **n** clubs are scheduled in the hall at the same time. Count how many joint assembly days there are among days **1, 2, ..., D**.

### Input
The first line contains two integers n and D. The second line contains n integers p_1 ... p_n, the club periods.

### Output
One integer: the number of days d with 1 <= d <= D such that every club uses the hall on day d.

### Constraints
- 1 <= n <= 200 000
- 1 <= D <= 10^18
- 1 <= p_i <= 10^9
- The answer can exceed 2^31 (use 64-bit integers). Intermediate values may exceed 64 bits if computed carelessly.

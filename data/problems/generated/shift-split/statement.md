A neighbourhood bakery has **n** employees, numbered 1 to n, and two shifts: the early **morning shift** and the **evening shift**. The manager has a list of **m** feuding pairs. Two employees in a feuding pair must be put on **different** shifts. Every employee must be put on exactly one of the two shifts. An employee who appears in no pair can work either shift.

Nobody likes starting at 4 a.m., so the manager wants to put as **few employees as possible on the morning shift**. Print the **minimum number of morning-shift employees** over all valid assignments. If no valid assignment exists, print **-1**.

### Input
The first line contains two integers n and m. Each of the next m lines contains two integers u and v: employees u and v must work different shifts.

### Output
Print one integer: the minimum possible size of the morning shift, or -1 if the constraints cannot all be satisfied.

### Constraints
- 1 <= n <= 100 000
- 0 <= m <= 100 000
- 1 <= u, v <= n and u != v
- The same pair may appear more than once, in either order.
- The answer is at most n, so it fits in a 32-bit integer.

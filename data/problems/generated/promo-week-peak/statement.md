A small coffee shop has kept a log of how many cups it sold on each of **n** consecutive days. The owner wants to plan a promotion that lasts exactly **k** consecutive days. She plans to repeat it during the stretch of the log where business was strongest.

Find the **maximum total number of cups sold over any k consecutive days**, and the **1-based index of the first day** of such a stretch. If several stretches reach the same maximum total, report the one that starts earliest.

### Input
The first line has two integers n and k. The second line has n integers a1 ... an, where ai is the number of cups sold on day i.

### Output
Two integers separated by a space: the maximum total over k consecutive days, and the smallest starting day index achieving it.

### Constraints
- 1 <= k <= n <= 200 000
- 0 <= ai <= 10^9
- The total can exceed 2^31 (up to 2*10^14), so use 64-bit integers.

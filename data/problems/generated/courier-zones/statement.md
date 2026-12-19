A bike courier plans her next **n** days. The city is split into **k** delivery zones, and for every day she has a forecast of her net earnings in each zone: working zone z on day i earns **e[i][z]**. This value can be negative, because fuel and bike fees can exceed tips on a slow day. On each day she either works in exactly one zone or rests, which earns 0.

Her bike lives at the depot of the zone she worked in most recently. Resting does not move the bike. Working in a zone different from the one she last worked in costs a transfer fee of **C**. Her very first working day is free of any fee, and so is working the same zone again, even after rest days. Find the **maximum total profit**: the sum of earnings minus the sum of transfer fees. She may rest every day, so the answer is at least 0.

### Input
The first line contains three integers n, k and C. Each of the next n lines contains k integers. The z-th integer on the i-th of these lines is e[i][z].

### Output
One integer: the maximum total profit.

### Constraints
- 1 <= n, k and n * k <= 200 000
- -10^9 <= e[i][z] <= 10^9
- 0 <= C <= 10^9
- The answer can exceed 2^31, so use 64-bit integers.

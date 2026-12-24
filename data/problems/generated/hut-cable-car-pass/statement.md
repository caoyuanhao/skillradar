A mountain hut network has **n** huts numbered 1 to n. Hikers start at the valley hut (hut 1) and want to reach the summit hut (hut n). There are **m** hiking trails, and each one connects two huts. A trail can be walked in either direction and takes **w** minutes.

The area also has **k** cable cars. Each cable car runs **one way only**, from hut a to hut b, and the ride takes **c** minutes. A hiker buys a single-ride pass, so they may take **at most one** cable car ride during the whole trip, at any point along the way. Find the **minimum total time** to get from hut 1 to hut n, or report that it is impossible.

### Input
The first line has three integers n, m and k.
Each of the next m lines has three integers u v w: a trail between huts u and v that takes w minutes in either direction.
Each of the next k lines has three integers a b c: a one-way cable car from hut a to hut b that takes c minutes.

### Output
One integer: the minimum total travel time from hut 1 to hut n using at most one cable car ride. Print -1 if hut n cannot be reached. If n = 1, the answer is 0.

### Constraints
- 1 <= n <= 50 000
- 0 <= m <= 100 000
- 0 <= k <= 50 000
- 1 <= u, v, a, b <= n, u != v, a != b
- 1 <= w, c <= 10^6
- Several trails or cable cars may connect the same pair of huts.
- The answer can exceed 2^31, so use 64-bit integers.

A recording studio is booking session musicians for a song. There are **n** available musicians. Musician i charges a fee of **c_i** and can cover some of the song's **k** required parts, which are numbered 1 to k (for example vocals, bass or strings). Some pairs of musicians refuse to work in the same session.

A **lineup** is a set of musicians that satisfies all three rules: every one of the k parts is covered by at least one musician in the set, no two musicians in the set refuse to work together, and the total fee is at most the budget **B**. Count the number of different lineups. Two lineups are different if some musician is in one and not in the other.

### Input
The first line has four integers n, k, B and p, where p is the number of refusing pairs.
The next n lines describe musicians 1 to n in order. Each line starts with c_i and t_i, followed by t_i distinct integers in the range 1 to k: the parts this musician can cover.
The next p lines each have two integers u and v, meaning musicians u and v refuse to be in the same lineup.

### Output
One integer: the number of valid lineups.

### Constraints
- 1 <= n <= 20
- 1 <= k <= 10
- 0 <= B <= 2*10^9
- 1 <= c_i <= 10^8, so a total fee can exceed 2^31
- 0 <= t_i <= k
- 0 <= p <= n(n-1)/2, with 1 <= u, v <= n, u != v, and every unordered pair listed at most once
- The answer is less than 2^20.

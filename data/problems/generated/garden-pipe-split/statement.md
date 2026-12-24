The community garden on Elm Street waters all of its plots from a single main tap at **plot 1**. Every other plot i receives water through one pipe coming from its **parent plot p_i**, so the pipes form a tree rooted at plot 1. Plot i needs **w_i** litres of water per week.

The garden committee wants to split the watering work between two volunteer teams by closing **exactly one pipe**. If the pipe feeding plot v (from p_v to v) is closed, the first team takes care of plot v and every plot that received its water through v. The second team takes care of all remaining plots. The **imbalance** of this choice is the absolute difference between the total weekly water demand of the two teams. Find the **minimum possible imbalance** and the plot v whose pipe should be closed to achieve it. If several plots give the same minimum imbalance, choose the **smallest plot number v**.

Note that plot numbers are not necessarily ordered from the tap outward: a parent may have a larger number than its child.

### Input
The first line contains n, the number of plots. The second line contains n integers w_1 ... w_n. The third line contains n-1 integers p_2 ... p_n, where p_i is the parent plot of plot i.

### Output
Two integers separated by a space: the minimum imbalance and the smallest plot v (2 <= v <= n) achieving it.

### Constraints
- 2 <= n <= 100 000
- 1 <= w_i <= 10^9
- 1 <= p_i <= n, p_i != i; the parent pointers form a tree rooted at plot 1 (every plot reaches plot 1 by following parents)
- The totals and the imbalance can exceed 2^31 (up to about 10^14); use 64-bit integers.

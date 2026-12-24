A city bike-sharing company maps its downtown as a grid of **n** rows and **m** columns of blocks. A block either has no docking station (shown as `.`) or has a station holding some bikes, shown as a single digit `1` to `9` giving the number of parked bikes.

Riders can only walk a bike between stations on blocks that share a side (up, down, left, right; diagonal blocks are not adjacent). A **service zone** is a maximal group of station blocks that are connected this way. The company wants to know the **number of service zones** and the **largest total number of bikes parked in a single zone**.

### Input
The first line contains two integers n and m. Each of the next n lines contains a string of exactly m characters, each either `.` or a digit from `1` to `9`.

### Output
Print two integers separated by a space: the number of service zones and the maximum total bikes in one zone. If there are no stations at all, print `0 0`.

### Constraints
- 1 <= n, m <= 700
- Each character is `.` or one of `1`..`9`
- The answer fits in a 32-bit signed integer (at most 9 * 490 000 bikes).

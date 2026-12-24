A neighbourhood print shop has a single high-speed printer. Every morning it reviews the **n** jobs submitted overnight, numbered 1 to n in order of submission. Job i has a **service class c_i**: 1 = express, 2 = standard, 3 = economy. It also has **p_i pages**.

The shop prints the jobs one after another with no gaps, starting at minute 0, and the printer produces exactly one page per minute. The order is fixed by a strict policy:

- jobs with a smaller class number go first;
- within the same class, jobs with fewer pages go first;
- if the class and page count are both equal, the job with the smaller job number goes first.

For every job, report the **minute at which it finishes printing**. This is the total number of pages of that job and of all jobs printed before it.

### Input
The first line contains n. Each of the next n lines contains two integers c_i and p_i, describing job i.

### Output
Print n integers on one line, separated by single spaces. The i-th integer is the finishing minute of job i, with jobs listed in input order.

### Constraints
- 1 <= n <= 100 000
- c_i is 1, 2 or 3
- 1 <= p_i <= 100 000
- Finishing times can reach 10^10, which exceeds 2^31, so use 64-bit integers.

Every patient on a hospital ward wears a wristband with a lowercase **code**. The bedside scanner reads a code one letter at a time. Two wristbands are only as distinguishable as their shared start: if two codes have a **longest common prefix of length L**, the scanner cannot tell them apart for the first L letters. Several patients may have exactly the same code, and then the common prefix is the whole code.

The ward's **confusion score** is the sum of the longest-common-prefix lengths over all **unordered pairs of different patients** currently on the ward. You are given **q** events in order. Each event either admits a patient with a given code or discharges one patient with a given code. After every event, print the current confusion score.

### Input
The first line contains an integer q, the number of events. Each of the next q lines has the form `+ s` (admit a patient whose code is s) or `- s` (discharge one patient whose code is s).

### Output
Print q lines. The i-th line is the confusion score after the first i events.

### Constraints
- 1 <= q <= 100 000
- Each code s consists of lowercase English letters and has length at least 1.
- The total length of all codes in the input (over all events) is at most 500 000.
- For every `- s` event, at least one patient with code exactly s is on the ward at that moment.
- The ward is empty before the first event.
- The answer can exceed 2^31 (use 64-bit integers).

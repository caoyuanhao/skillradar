A ferry company records its vehicle queue as a singly linked list. The vehicles are numbered 1 to n. The queue starts at vehicle **head**, and **next[i]** is the vehicle directly behind vehicle i, or 0 if vehicle i is last.

Vehicles board in consecutive groups of **k**, following the queue order from the front. The last group may have fewer than k vehicles. Groups are numbered 1, 2, 3, ... from the front. Odd-numbered groups go to the upper deck, and those vehicles leave in the **reverse** of their order inside the group. Even-numbered groups go to the lower deck and leave in their **original** order. The same rule applies to the last group, even if it is short. Groups leave the ferry in order: group 1 first, then group 2, and so on.

Rewrite the queue so that it describes the unloading order. Report the new head and the new next pointer of every vehicle.

### Input
The first line contains n and k. The second line contains head. The third line contains n integers next[1] ... next[n].

### Output
On the first line, print the new head. On the second line, print n integers: the new next pointer of vehicles 1 through n. Use 0 for the last vehicle.

### Constraints
- 1 <= n <= 100 000
- 1 <= k <= n
- 1 <= head <= n, and 0 <= next[i] <= n
- Following next pointers from head visits every vehicle exactly once and then ends with 0.
- All values fit in 32-bit integers.

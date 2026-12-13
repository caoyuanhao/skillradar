A config format nests sections with three kinds of brackets: `()`, `[]` and `{}`. A file is valid when every bracket is closed by the matching kind, in the right order.

Given the bracket skeleton of a file, print its maximum nesting depth if it is valid, or −1 if it is not.

### Input
One line with a string s of the characters `()[]{}`.

### Output
The maximum depth, or −1.

### Constraints
- 1 ≤ |s| ≤ 10⁶

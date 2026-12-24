The town library has a small glass display stand at the entrance. Each week the librarian puts exactly **two different books** side by side on it. The stand is only **W** millimetres wide, so two books fit together only if their thicknesses add up to **at most W**.

You are given the thicknesses of the **n** books in the featured collection. Count the number of unordered pairs of different books (i < j) that fit on the stand together, that is, pairs with **t_i + t_j <= W**. Books with equal thickness are still different books.

### Input
The first line contains two integers n and W. The second line contains n integers t_1 ... t_n, the thicknesses of the books.

### Output
Print one integer: the number of pairs (i, j) with i < j and t_i + t_j <= W.

### Constraints
- 1 <= n <= 200 000
- 1 <= t_i <= 10^9
- 1 <= W <= 2*10^9
- The answer can exceed 2^31 (use 64-bit integers).

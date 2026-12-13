#include <bits/stdc++.h>
using namespace std;
vector<int> par, sz;
int find(int x) { while (par[x] != x) { par[x] = par[par[x]]; x = par[x]; } return x; }
int main() {
    ios::sync_with_stdio(false); cin.tie(nullptr);
    int n, q; cin >> n >> q;
    par.resize(n + 1); sz.assign(n + 1, 1);
    iota(par.begin(), par.end(), 0);
    int groups = n; string out;
    while (q--) {
        char t; cin >> t;
        if (t == 'C') { out += to_string(groups); out += '\n'; continue; }
        int a, b; cin >> a >> b; a = find(a); b = find(b);
        if (t == 'U') { if (a != b) { if (sz[a] < sz[b]) swap(a, b); par[b] = a; sz[a] += sz[b]; groups--; } }
        else out += a == b ? "YES\n" : "NO\n";
    }
    cout << out;
}

#include <bits/stdc++.h>
#include <ext/pb_ds/assoc_container.hpp>
#include <ext/pb_ds/tree_policy.hpp>
using namespace std;
using namespace __gnu_pbds;
// Order-statistics tree keyed by (value, index): independent of the two-heap reference.
typedef tree<pair<long long, int>, null_type, less<pair<long long, int>>, rb_tree_tag,
             tree_order_statistics_node_update> ost;
int main() {
    ios::sync_with_stdio(false); cin.tie(nullptr);
    int n; cin >> n;
    ost t; string out;
    for (int i = 0; i < n; i++) {
        long long x; cin >> x; t.insert({x, i});
        out += to_string(t.find_by_order((t.size() - 1) / 2)->first); out += '\n';
    }
    cout << out;
}

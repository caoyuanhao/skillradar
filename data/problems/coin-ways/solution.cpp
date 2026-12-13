#include <bits/stdc++.h>
using namespace std;
int main() {
    int n, t; cin >> n >> t;
    vector<int> c(n);
    for (auto& x : c) cin >> x;
    const long long MOD = 1000000007;
    vector<long long> dp(t + 1, 0);
    dp[0] = 1;
    for (int x : c) for (int v = x; v <= t; v++) { dp[v] += dp[v - x]; if (dp[v] >= MOD) dp[v] -= MOD; }
    cout << dp[t] << "\n";
}

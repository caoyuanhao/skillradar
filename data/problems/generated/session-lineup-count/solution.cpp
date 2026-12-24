#include <bits/stdc++.h>
using namespace std;

int n, k, p;
long long B;
long long c[20];
int sk[20], conf[20], suf[21];
int fullMask;
long long cnt = 0;

void dfs(int i, long long cost, int s, int mask) {
    if ((s | suf[i]) != fullMask) return;
    if (i == n) { cnt++; return; }
    dfs(i + 1, cost, s, mask);
    if (!(conf[i] & mask) && cost + c[i] <= B)
        dfs(i + 1, cost + c[i], s | sk[i], mask | (1 << i));
}

int main() {
    ios::sync_with_stdio(false);
    cin.tie(nullptr);
    cin >> n >> k >> B >> p;
    for (int i = 0; i < n; i++) {
        int t;
        cin >> c[i] >> t;
        sk[i] = 0;
        for (int j = 0; j < t; j++) {
            int x; cin >> x;
            sk[i] |= 1 << (x - 1);
        }
        conf[i] = 0;
    }
    for (int i = 0; i < p; i++) {
        int u, v; cin >> u >> v; u--; v--;
        conf[u] |= 1 << v;
        conf[v] |= 1 << u;
    }
    fullMask = (1 << k) - 1;
    suf[n] = 0;
    for (int i = n - 1; i >= 0; i--) suf[i] = suf[i + 1] | sk[i];
    dfs(0, 0, 0, 0);
    cout << cnt << "\n";
    return 0;
}

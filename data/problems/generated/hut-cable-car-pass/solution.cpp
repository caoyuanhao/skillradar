#include <bits/stdc++.h>
using namespace std;
typedef long long ll;
const ll INF = LLONG_MAX / 4;
int n, m, k;
vector<vector<pair<int,int>>> adj;
vector<ll> dij(int s) {
    vector<ll> dist(n + 1, INF);
    dist[s] = 0;
    priority_queue<pair<ll,int>, vector<pair<ll,int>>, greater<pair<ll,int>>> pq;
    pq.push({0, s});
    while (!pq.empty()) {
        auto [du, u] = pq.top(); pq.pop();
        if (du > dist[u]) continue;
        for (auto [v, w] : adj[u]) {
            ll nd = du + w;
            if (nd < dist[v]) { dist[v] = nd; pq.push({nd, v}); }
        }
    }
    return dist;
}
int main() {
    ios::sync_with_stdio(false);
    cin.tie(nullptr);
    cin >> n >> m >> k;
    adj.assign(n + 1, {});
    for (int i = 0; i < m; i++) {
        int u, v, w; cin >> u >> v >> w;
        adj[u].push_back({v, w});
        adj[v].push_back({u, w});
    }
    vector<array<int,3>> cb(k);
    for (int i = 0; i < k; i++) cin >> cb[i][0] >> cb[i][1] >> cb[i][2];
    vector<ll> d1 = dij(1), dn = dij(n);
    ll best = d1[n];
    for (auto &e : cb) {
        if (d1[e[0]] < INF && dn[e[1]] < INF) best = min(best, d1[e[0]] + e[2] + dn[e[1]]);
    }
    cout << (best >= INF ? -1 : best) << "\n";
    return 0;
}

#include <bits/stdc++.h>
using namespace std;
int main() {
    ios::sync_with_stdio(false); cin.tie(nullptr);
    int r, c; cin >> r >> c;
    vector<string> g(r);
    for (auto& row : g) cin >> row;
    int sy = 0, sx = 0;
    for (int y = 0; y < r; y++) for (int x = 0; x < c; x++) if (g[y][x] == 'S') { sy = y; sx = x; }
    vector<int> dist(r * c, -1);
    queue<pair<int, int>> q; q.push({sy, sx}); dist[sy * c + sx] = 0;
    const int dy[] = {-1, 1, 0, 0}, dx[] = {0, 0, -1, 1};
    while (!q.empty()) {
        auto [y, x] = q.front(); q.pop();
        if (g[y][x] == 'E') { cout << dist[y * c + x] << "\n"; return 0; }
        for (int d = 0; d < 4; d++) {
            int ny = y + dy[d], nx = x + dx[d];
            if (ny < 0 || ny >= r || nx < 0 || nx >= c || g[ny][nx] == '#' || dist[ny * c + nx] >= 0) continue;
            dist[ny * c + nx] = dist[y * c + x] + 1; q.push({ny, nx});
        }
    }
    cout << -1 << "\n";
}

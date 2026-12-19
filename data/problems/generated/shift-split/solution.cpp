#include <cstdio>
#include <vector>
using namespace std;

static char buf[1 << 25];
static size_t blen = 0, bpos = 0;

static int readInt(){
    while(bpos < blen && (buf[bpos] < '0' || buf[bpos] > '9')) bpos++;
    int x = 0;
    while(bpos < blen && buf[bpos] >= '0' && buf[bpos] <= '9'){
        x = x * 10 + (buf[bpos] - '0');
        bpos++;
    }
    return x;
}

int main(){
    blen = fread(buf, 1, sizeof(buf), stdin);
    int n = readInt();
    int m = readInt();
    vector<int> eu(m), ev(m), deg(n + 2, 0);
    for(int i = 0; i < m; i++){
        eu[i] = readInt();
        ev[i] = readInt();
        deg[eu[i]]++;
        deg[ev[i]]++;
    }
    vector<int> start(n + 2, 0);
    for(int i = 1; i <= n; i++) start[i + 1] = start[i] + deg[i];
    vector<int> adj(2 * (size_t)m + 1);
    vector<int> fillp(start.begin(), start.end());
    for(int i = 0; i < m; i++){
        adj[fillp[eu[i]]++] = ev[i];
        adj[fillp[ev[i]]++] = eu[i];
    }
    vector<int> col(n + 1, -1);
    vector<int> q(n + 1);
    long long total = 0;
    for(int s = 1; s <= n; s++){
        if(col[s] != -1) continue;
        col[s] = 0;
        int head = 0, tail = 0;
        q[tail++] = s;
        long long c0 = 1, c1 = 0;
        while(head < tail){
            int x = q[head++];
            int cx = col[x];
            for(int k = start[x]; k < start[x + 1]; k++){
                int y = adj[k];
                if(col[y] == -1){
                    col[y] = 1 - cx;
                    if(col[y] == 0) c0++; else c1++;
                    q[tail++] = y;
                } else if(col[y] == cx){
                    printf("-1\n");
                    return 0;
                }
            }
        }
        total += (c0 < c1 ? c0 : c1);
    }
    printf("%lld\n", total);
    return 0;
}

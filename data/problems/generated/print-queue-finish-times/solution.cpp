#include <bits/stdc++.h>
using namespace std;
int main(){
    ios::sync_with_stdio(false);
    cin.tie(nullptr);
    int n;
    if(!(cin>>n)) return 0;
    vector<int> c(n), p(n), idx(n);
    for(int i=0;i<n;i++){cin>>c[i]>>p[i]; idx[i]=i;}
    sort(idx.begin(), idx.end(), [&](int a, int b){
        if(c[a]!=c[b]) return c[a]<c[b];
        if(p[a]!=p[b]) return p[a]<p[b];
        return a<b;
    });
    vector<long long> res(n);
    long long t=0;
    for(int i: idx){ t+=p[i]; res[i]=t; }
    string out;
    out.reserve((size_t)n*12+2);
    for(int i=0;i<n;i++){
        if(i) out.push_back(' ');
        out += to_string(res[i]);
    }
    out.push_back('\n');
    fwrite(out.data(),1,out.size(),stdout);
    return 0;
}

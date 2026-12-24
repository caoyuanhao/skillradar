#include <bits/stdc++.h>
using namespace std;
int main(){
    int n,k; if(scanf("%d %d",&n,&k)!=2) return 0;
    int head; scanf("%d",&head);
    vector<int> nxt(n+1);
    for(int i=1;i<=n;i++) scanf("%d",&nxt[i]);
    int newHead=0, prevTail=0, cur=head, g=0;
    while(cur){
        g++;
        int gHead=cur, cnt=0;
        if(g%2==1){
            int prev=0;
            while(cur && cnt<k){ int nx=nxt[cur]; nxt[cur]=prev; prev=cur; cur=nx; cnt++; }
            int newGH=prev, newGT=gHead;
            if(prevTail) nxt[prevTail]=newGH; else newHead=newGH;
            nxt[newGT]=0;
            prevTail=newGT;
        } else {
            int last=cur;
            while(cur && cnt<k){ last=cur; cur=nxt[cur]; cnt++; }
            if(prevTail) nxt[prevTail]=gHead; else newHead=gHead;
            nxt[last]=0;
            prevTail=last;
        }
    }
    string out;
    out.reserve((size_t)n*8+16);
    out += to_string(newHead); out += '\n';
    for(int i=1;i<=n;i++){ out += to_string(nxt[i]); out += (i==n?'\n':' '); }
    fwrite(out.data(),1,out.size(),stdout);
    return 0;
}

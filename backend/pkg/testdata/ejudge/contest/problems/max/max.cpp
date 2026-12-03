#include <algorithm>
#include <cstdio>

int main() {
    int n;
    std::scanf("%d", &n);
    int best = -2000000000;
    for (int i = 0; i < n; i++) {
        int x;
        std::scanf("%d", &x);
        best = std::max(best, x);
    }
    std::printf("%d\n", best);
}

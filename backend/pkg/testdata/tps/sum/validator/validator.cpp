#include <cstdio>
#include <cstring>

// Takes the subtask as its first argument, as TPS passes it.
int main(int argc, char *argv[]) {
    if (argc < 2) return 1;
    long long limit = 0;
    if (strcmp(argv[1], "small") == 0) limit = 100;
    if (strcmp(argv[1], "full") == 0 || strcmp(argv[1], "samples") == 0) limit = 2000000000;
    long long a, b;
    return scanf("%lld %lld", &a, &b) == 2 && a >= 1 && b >= 1 && a <= limit && b <= limit ? 0 : 1;
}

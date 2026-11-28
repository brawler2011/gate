#include <cstdio>
#include <cstdlib>
#include <string>

// The group's full score is the flag after the feedback directory.
int main(int argc, char** argv) {
    if (argc < 5) return 1;
    long long n, got;
    FILE* answer = std::fopen(argv[2], "r");
    if (!answer || std::fscanf(answer, "%lld", &n) != 1) return 1;
    double full = std::atof(argv[4]);
    bool ok = std::scanf("%lld", &got) == 1 && got >= 1 && got <= n;
    FILE* score = std::fopen((std::string(argv[3]) + "score.txt").c_str(), "w");
    // Kattis validators write a zero score when they reject.
    std::fprintf(score, "%.6f\n", ok ? full * got / n : 0.0);
    return ok ? 42 : 43;
}

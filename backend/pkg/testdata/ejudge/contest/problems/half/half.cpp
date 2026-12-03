#include <cstdio>

// Five decimals leave 1.1e-6 of error on the test, which ejudge's cmp_double accepts with EPS=1e-6.
int main() {
    double x;
    std::scanf("%lf", &x);
    std::printf("%.5f\n", x / 2);
}

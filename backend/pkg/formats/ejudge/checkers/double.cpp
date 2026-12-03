#include "testlib.h"

#include <algorithm>
#include <cerrno>
#include <cmath>
#include <cstdlib>
#include <string>

// ejudge's cmp_double family: EJUDGE_EPS is EPS, which ejudge widens by 1.125 and applies to mantissas beyond 1 unless ABSOLUTE.
#ifdef EJUDGE_LONG
typedef long double real;
#else
typedef double real;
#endif

static real read(InStream &in, TResult bad, const char *what) {
    std::string s = in.readWord();
    if (s.rfind("\xEF\xBB\xBF", 0) == 0) s.erase(0, 3);
    char *end = nullptr;
    errno = 0;
#ifdef EJUDGE_LONG
    real v = strtold(s.c_str(), &end);
#else
    real v = strtod(s.c_str(), &end);
#endif
    if (s.empty() || *end) quitf(bad, "%s: %s is not a number", what, compress(s).c_str());
    if (errno) quitf(bad, "%s: %s is out of range", what, compress(s).c_str());
    return v;
}

static bool equal(real v1, real v2) {
    if (std::isnan(v1) || std::isnan(v2)) return std::isnan(v1) && std::isnan(v2);
    if (std::isinf(v1) || std::isinf(v2)) return std::isinf(v1) && std::isinf(v2) && std::signbit(v1) == std::signbit(v2);
#ifndef EJUDGE_ABSOLUTE
    if (std::fabs(v1) > 1 || std::fabs(v2) > 1) {
        if (std::signbit(v1) != std::signbit(v2)) return false;
        int e1, e2;
        real m1 = std::frexp(v1, &e1), m2 = std::frexp(v2, &e2);
        if (std::abs(e1 - e2) > 1) return false;
        int em = std::min(e1, e2);
        return std::fabs(std::ldexp(m1, e1 - em) - std::ldexp(m2, e2 - em)) <= 1.125 * EJUDGE_EPS;
    }
#endif
    return std::fabs(v1 - v2) <= 1.125 * EJUDGE_EPS;
}

int main(int argc, char *argv[]) {
    registerTestlibCmd(argc, argv);
#ifdef EJUDGE_SEQ
    int n = 0;
    while (!ans.seekEof()) {
        n++;
        real corr = read(ans, _fail, "correct");
        if (ouf.seekEof()) quitf(_wa, "Too few numbers in the output");
        real out = read(ouf, _pe, "output");
        if (!equal(out, corr)) quitf(_wa, "Answers differ: [%d]: output: %.10Lg, correct: %.10Lg", n, (long double)out, (long double)corr);
    }
    if (!ouf.seekEof()) quitf(_wa, "Too many numbers in the output");
    quitf(_ok, "%d numbers", n);
#else
    real corr = read(ans, _fail, "correct");
    if (!ans.seekEof()) quitf(_fail, "correct: garbage after the number");
    real out = read(ouf, _pe, "output");
    if (!ouf.seekEof()) quitf(_pe, "output: garbage after the number");
    if (!equal(out, corr)) quitf(_wa, "Answers do not match: output: %.10Lg, correct: %.10Lg", (long double)out, (long double)corr);
    quitf(_ok, "%.10Lg", (long double)out);
#endif
}

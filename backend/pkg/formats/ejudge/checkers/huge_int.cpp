#include "testlib.h"

#include <cctype>
#include <string>

// ejudge's cmp_huge_int: one integer of any length, equal after dropping a plus sign and leading zeros.
static std::string token(InStream &in) {
    std::string s = in.readWord();
    if (s.rfind("\xEF\xBB\xBF", 0) == 0) s.erase(0, 3);
    return s;
}

static bool number(const std::string &s) {
    size_t i = !s.empty() && (s[0] == '+' || s[0] == '-');
    if (i == s.size()) return false;
    for (; i < s.size(); i++) {
        if (!isdigit((unsigned char)s[i])) return false;
    }
    return true;
}

static std::string normalize(std::string s) {
    std::string sign;
    if (s[0] == '+' || s[0] == '-') {
        if (s[0] == '-') sign = "-";
        s.erase(0, 1);
    }
    size_t digits = s.find_first_not_of('0');
    if (digits == std::string::npos) return "0";
    return sign + s.substr(digits);
}

int main(int argc, char *argv[]) {
    registerTestlibCmd(argc, argv);
    std::string corr = token(ans);
    if (!ans.seekEof()) quitf(_fail, "correct: garbage after the number");
    if (!number(corr)) quitf(_fail, "correct: not a number");
    std::string out = token(ouf);
    if (!ouf.seekEof()) quitf(_pe, "output: garbage after the number");
    if (!number(out)) quitf(_pe, "output: not a number");
    if (normalize(out) != normalize(corr)) quitf(_wa, "Wrong answer: output: %s, correct: %s", compress(out).c_str(), compress(corr).c_str());
    quitf(_ok, "%s", compress(normalize(out)).c_str());
}

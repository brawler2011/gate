#include "testlib.h"

#include <string>
#include <strings.h>

// ejudge's cmp_yesno: a letter case mismatch is a presentation error unless CASE_INSENSITIVE is set.
static std::string token(InStream &in) {
    std::string s = in.readWord();
    if (s.rfind("\xEF\xBB\xBF", 0) == 0) s.erase(0, 3);
    return s;
}

static bool yesno(const std::string &s) {
    return !strcasecmp(s.c_str(), "yes") || !strcasecmp(s.c_str(), "no");
}

int main(int argc, char *argv[]) {
    registerTestlibCmd(argc, argv);
    std::string out = token(ouf), corr = token(ans);
    if (!yesno(corr)) quitf(_fail, "Correct answer is neither yes nor no");
    if (!yesno(out)) quitf(_pe, "User answer is neither yes nor no");
    if (strcasecmp(out.c_str(), corr.c_str())) quitf(_wa, "Answers do not match");
#ifndef EJUDGE_CASE_INSENSITIVE
    if (out != corr) quitf(_pe, "Letter case mismatch");
#endif
    if (!ans.seekEof()) quitf(_fail, "correct: garbage after the answer");
    if (!ouf.seekEof()) quitf(_pe, "output: garbage after the answer");
    quitf(_ok, "%s", out.c_str());
}

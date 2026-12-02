#include "testlib.h"

#include <cctype>
#include <string>
#include <vector>

// ejudge's cmp_file: lines match without trailing spaces or trailing empty lines; cmp_file_nospace also drops empty lines and squeezes spaces.
static std::vector<std::string> readLines(InStream &in) {
    std::vector<std::string> lines;
    while (!in.eof()) lines.push_back(in.readLine());
    if (!lines.empty() && lines[0].rfind("\xEF\xBB\xBF", 0) == 0) lines[0].erase(0, 3);
    for (auto &line : lines) {
        while (!line.empty() && isspace((unsigned char)line.back())) line.pop_back();
    }
    while (!lines.empty() && lines.back().empty()) lines.pop_back();
#ifdef EJUDGE_NOSPACE
    std::vector<std::string> squeezed;
    for (const auto &line : lines) {
        if (line.empty()) continue;
        std::string s;
        bool space = false;
        for (unsigned char c : line) {
            if (isspace(c)) {
                space = !s.empty();
                continue;
            }
            if (space) s += ' ';
            space = false;
            s += (char)c;
        }
        squeezed.push_back(s);
    }
    lines = squeezed;
#endif
    return lines;
}

static bool same(const std::string &a, const std::string &b) {
#ifdef EJUDGE_NOCASE
    if (a.size() != b.size()) return false;
    for (size_t i = 0; i < a.size(); i++) {
        if (tolower((unsigned char)a[i]) != tolower((unsigned char)b[i])) return false;
    }
    return true;
#else
    return a == b;
#endif
}

int main(int argc, char *argv[]) {
    registerTestlibCmd(argc, argv);
    std::vector<std::string> out = readLines(ouf), corr = readLines(ans);
    if (out.size() != corr.size()) quitf(_wa, "Different number of lines: output: %d, correct: %d", (int)out.size(), (int)corr.size());
    for (size_t i = 0; i < out.size(); i++) {
        if (!same(out[i], corr[i])) quitf(_wa, "Line %d differs", (int)i + 1);
    }
    quitf(_ok, "%d lines", (int)out.size());
}

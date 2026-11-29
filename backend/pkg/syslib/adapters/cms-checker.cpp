// Runs a CMS checker as a testlib checker: input output answer. CMS passes input, answer and output, and the checker prints the
// share of the points on standard output and its message on standard error.
#include "adapter.h"

int main(int argc, char *argv[]) {
    if (argc < 4) quit(FAIL, "usage: input output answer");
    int code = run({argv[1], argv[3], argv[2]}, nullptr, "wrapped.out");
    std::string message = slurp("wrapped.err");
    message = message.substr(0, message.find('\n'));
    if (code != 0) quit(FAIL, "exit code " + std::to_string(code) + ": " + slurp("wrapped.err"));
    std::istringstream out(slurp("wrapped.out"));
    double share;
    if (!(out >> share) || share < 0 || share > 1) quit(FAIL, "the checker printed no share of the points from 0 to 1");
    points(share, message);
}

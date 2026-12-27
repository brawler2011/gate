// Runs an ICPC output validator as a testlib checker: input output answer [worth [flags...]].
// worth is the test's points, which score.txt counts against; without it score.txt is ignored.
#include "adapter.h"

int main(int argc, char *argv[]) {
    if (argc < 4) quit(FAIL, "usage: input output answer [worth [flags...]]");
    std::vector<std::string> args = {argv[1], argv[3], "feedback/"};
    if (argc > 5) args.insert(args.end(), argv + 5, argv + argc);
    restore();
    int code = run(args, argv[2], nullptr);
    if (handoff(code)) quit(OK, slurp("feedback/judgemessage.txt"));
    verdict(code, argc > 4 ? atof(argv[4]) : 0);
}

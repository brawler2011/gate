// Runs an ICPC interactor as a testlib interactor: input output answer [worth [flags...]], talking to the solution on the inherited
// standard streams. ICPC interactors need the answer, and output stays empty, since they judge the dialogue themselves.
#include "adapter.h"

int main(int argc, char *argv[]) {
    if (argc < 4) quit(FAIL, "usage: input output answer [worth [flags...]]");
    std::vector<std::string> args = {argv[1], argv[3], "feedback/"};
    if (argc > 5) args.insert(args.end(), argv + 5, argv + argc);
    restore();
    int code = run(args, nullptr, nullptr);
    if (handoff(code)) quit(OK, slurp("feedback/judgemessage.txt"));
    verdict(code, argc > 4 ? atof(argv[4]) : 0);
}

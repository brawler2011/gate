// Runs an ICPC interactor as a testlib interactor: input output answer [worth [flags...]], talking to the solution on the inherited
// standard streams. ICPC interactors need the answer, and output stays empty, since they judge the dialogue themselves.
#include "adapter.h"

// verdict reads an ICPC result: 42 accepts, 43 rejects, and score.txt counts against worth when worth is positive.
[[noreturn]] void verdict(int code, double worth) {
    std::string message = slurp("feedback/judgemessage.txt");
    if (message.empty()) message = slurp("wrapped.err");
    if (code == 43) quit(WA, message);
    if (code != 42) quit(FAIL, "exit code " + std::to_string(code) + ": " + slurp("wrapped.err"));
    std::ifstream file("feedback/score.txt");
    if (worth <= 0 || !file) quit(OK, message);
    double score;
    std::string rest;
    if (!(file >> score) || file >> rest) quit(FAIL, "score.txt holds no single number");
    if (score < 0 || score > worth) quit(FAIL, "score.txt gives " + std::to_string(score) + " of " + std::to_string(worth));
    points(score / worth, message);
}

int main(int argc, char *argv[]) {
    if (argc < 4) quit(FAIL, "usage: input output answer [worth [flags...]]");
    std::vector<std::string> args = {argv[1], argv[3], "feedback/"};
    if (argc > 5) args.insert(args.end(), argv + 5, argv + argc);
    restore();
    int code = run(args, nullptr, nullptr);
    if (handoff(code)) quit(OK, slurp("feedback/judgemessage.txt"));
    verdict(code, argc > 4 ? atof(argv[4]) : 0);
}

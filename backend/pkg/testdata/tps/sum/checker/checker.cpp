// A CMS checker: input, answer and output come as arguments; the share of the points goes to standard output.
#include <fstream>
#include <iostream>

int main(int argc, char **argv) {
    if (argc != 4) return 1;
    std::ifstream answer(argv[2]), output(argv[3]);
    long long want, got;
    answer >> want;
    if (!(output >> got)) {
        std::cout << 0 << std::endl;
        std::cerr << "no number" << std::endl;
    } else if (got == want) {
        std::cout << 1 << std::endl;
        std::cerr << "correct" << std::endl;
    } else if (got == want - 1) {
        std::cout << 0.5 << std::endl;
        std::cerr << "off by one" << std::endl;
    } else {
        std::cout << 0 << std::endl;
        std::cerr << "wrong" << std::endl;
    }
}

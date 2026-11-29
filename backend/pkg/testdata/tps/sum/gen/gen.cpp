#include <cstdio>

int main(int argc, char **argv) {
    if (argc != 3) return 1;
    std::printf("%s %s\n", argv[1], argv[2]);
}

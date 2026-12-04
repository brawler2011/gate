# Usage: kotlinc-jar <jar> <source>...; testlib4j goes on the classpath and into the jar, as javac-jar does for Java.
set -eu
out=$1
shift
kotlinc -J-XX:ActiveProcessorCount=1 -nowarn -include-runtime -cp "$TESTLIB4J" -d "$out" "$@"
mkdir testlib
(cd testlib && jar --extract --file "$TESTLIB4J")
rm -rf testlib/META-INF
jar --update --file "$out" -C testlib .
# testlib4j's CheckerFramework.main finds the checker class through Checker-Class; NERC checkers name it Check.
classes=$(jar --list --file "$out")
if [[ $'\n'$classes$'\n' == *$'\nCheck.class\n'* ]]; then
  echo "Checker-Class: Check" > manifest.txt
  jar --update --file "$out" --manifest manifest.txt
fi

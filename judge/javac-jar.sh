# Usage: javac-jar <jar> <main class> <source>...; a jar keeps every class javac emits, nested ones included.
# Library jars in the working directory go on the classpath and into the jar, which then runs alone.
set -eu
out=$1 main=$2
shift 2
mkdir classes
# The system testlib4j goes first, so a package's own copy replaces it.
(cd classes && jar --extract --file "$TESTLIB4J")
cp=.
for lib in *.jar; do
  [ -f "$lib" ] || continue
  cp=$cp:$lib
  (cd classes && jar --extract --file "../$lib")
done
# Their manifests, signatures and module descriptors would conflict with the program's jar; services stay.
rm -f classes/META-INF/MANIFEST.MF classes/META-INF/*.SF classes/META-INF/*.RSA classes/META-INF/*.DSA classes/META-INF/*.EC classes/module-info.class
javac -cp "$cp:$TESTLIB4J" -d classes "$@"
# testlib4j's CheckerFramework.main finds the checker class through Checker-Class.
echo "Checker-Class: $main" > manifest.txt
entry=$main
# Classic NEERC checkers implement ru.ifmo.testlib.Checker without a main, as testlib4j's runner starts them.
sources=$(cat "$@")
if [[ $sources != *"void main"* && $sources == *ru.ifmo.testlib* ]]; then
  entry=ru.ifmo.testlib.CheckerFramework
fi
jar --create --file "$out" --main-class "$entry" --manifest manifest.txt -C classes .

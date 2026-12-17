# Usage:
#   javac-jar <jar> <source.java>
#   javac-jar <jar> --main <main class> <source>...
# A jar keeps every class javac emits, nested ones included.
# Library jars in the working directory go on the classpath and into the jar, which then runs alone.
set -eu
out=$1
shift
if [ "$1" = "--main" ]; then
  main=$2
  entry=$main
  shift 2
else
  src=$1
  shift
  read -r file_name main entry < <(java -cp "$JAVA_ENTRY" JavaEntry "$src")
  target="${file_name}.java"
  if [ "$src" != "$target" ]; then
    mv -- "$src" "$target"
  fi
  set -- "$target" "$@"
fi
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
# Keep jar's temp file on the same tmpfs as $out so Files.move uses rename instead of cross-fs copy_file_range.
jar -J-Djava.io.tmpdir=. --create --file "$out" --main-class "$entry" --manifest manifest.txt -C classes .

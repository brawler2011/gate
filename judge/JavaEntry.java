import com.sun.source.tree.ClassTree;
import com.sun.source.tree.CompilationUnitTree;
import com.sun.source.tree.ImportTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.PrimitiveTypeTree;
import com.sun.source.tree.Tree;
import com.sun.source.util.JavacTask;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.List;
import javax.lang.model.element.Modifier;
import javax.lang.model.type.TypeKind;
import javax.tools.JavaCompiler;
import javax.tools.StandardJavaFileManager;
import javax.tools.ToolProvider;

// Inspects a Java source file using jdk.compiler's AST parser and prints:
//   <fileName> <mainClass> <entryClass>
public final class JavaEntry {
    public static void main(String[] args) throws Exception {
        if (args.length != 1) {
            System.err.println("usage: JavaEntry <source.java>");
            System.exit(2);
        }
        JavaCompiler compiler = ToolProvider.getSystemJavaCompiler();
        String fileName = "Main";
        String pkg = null;
        String publicType = null;
        String withMain = null;
        boolean hasMain = false;
        boolean usesTestlib = false;

        try (StandardJavaFileManager fm = compiler.getStandardFileManager(diag -> {}, null, StandardCharsets.UTF_8)) {
            var files = fm.getJavaFileObjects(Path.of(args[0]));
            JavacTask task = (JavacTask) compiler.getTask(null, fm, diag -> {}, List.of(), null, files);
            for (CompilationUnitTree unit : task.parse()) {
                if (unit.getPackageName() != null) {
                    pkg = unit.getPackageName().toString();
                }
                for (ImportTree imp : unit.getImports()) {
                    if (imp.getQualifiedIdentifier().toString().startsWith("ru.ifmo.testlib")) {
                        usesTestlib = true;
                    }
                }
                for (Tree decl : unit.getTypeDecls()) {
                    if (!(decl instanceof ClassTree ct)) {
                        continue;
                    }
                    String name = ct.getSimpleName().toString();
                    boolean typeHasMain = declaresMain(ct);
                    if (typeHasMain) {
                        hasMain = true;
                    }
                    if (!usesTestlib) {
                        for (Tree iface : ct.getImplementsClause()) {
                            if (iface.toString().contains("ru.ifmo.testlib")) {
                                usesTestlib = true;
                            }
                        }
                    }
                    if (name.isEmpty()) {
                        continue;
                    }
                    if (publicType == null && ct.getModifiers().getFlags().contains(Modifier.PUBLIC)) {
                        publicType = name;
                    }
                    if (withMain == null && typeHasMain) {
                        withMain = name;
                    }
                }
            }
        }

        if (publicType != null) {
            fileName = publicType;
        } else if (withMain != null) {
            fileName = withMain;
        }
        String mainClass = pkg != null && !pkg.isEmpty() ? pkg + "." + fileName : fileName;
        String entryClass = (!hasMain && usesTestlib) ? "ru.ifmo.testlib.CheckerFramework" : mainClass;
        System.out.println(fileName + " " + mainClass + " " + entryClass);
    }

    private static boolean declaresMain(ClassTree ct) {
        for (Tree member : ct.getMembers()) {
            if (member instanceof MethodTree mt
                    && mt.getName().contentEquals("main")
                    && mt.getReturnType() instanceof PrimitiveTypeTree pt
                    && pt.getPrimitiveTypeKind() == TypeKind.VOID) {
                return true;
            }
        }
        return false;
    }
}

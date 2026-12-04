rem   *** validation ***
call scripts\run-validator-tests.bat
call scripts\run-checker-tests.bat

rem    *** tests ***
md tests
call scripts\gen-input-via-stdout.bat "files\generator.exe 1 uwu" "tests\04" 4
call scripts\gen-input-via-stdout.bat "files\generator.exe 1 owo" "tests\05" 5
call scripts\gen-input-via-stdout.bat "files\generator.exe 1 orz" "tests\06" 6
call scripts\gen-input-via-stdout.bat "files\generator.exe 2 uwu" "tests\07" 7
call scripts\gen-input-via-stdout.bat "files\generator.exe 2 owo" "tests\08" 8
call scripts\gen-input-via-stdout.bat "files\generator.exe 2 orz" "tests\09" 9
call scripts\gen-input-via-stdout.bat "files\generator.exe 3 uwu" "tests\10" 10
call scripts\gen-input-via-stdout.bat "files\generator.exe 3 owo" "tests\11" 11
call scripts\gen-input-via-stdout.bat "files\generator.exe 3 orz" "tests\12" 12
call scripts\gen-input-via-stdout.bat "files\generator.exe 3 bread" "tests\13" 13
call scripts\gen-input-via-stdout.bat "files\generator.exe 3 stars" "tests\14" 14
call scripts\gen-answer.bat tests\01 tests\01.a "tests" "sample"
call scripts\gen-answer.bat tests\02 tests\02.a "tests" "st1"
call scripts\gen-answer.bat tests\03 tests\03.a "tests" "st1"
call scripts\gen-answer.bat tests\04 tests\04.a "tests" "st1"
call scripts\gen-answer.bat tests\05 tests\05.a "tests" "st1"
call scripts\gen-answer.bat tests\06 tests\06.a "tests" "st1"
call scripts\gen-answer.bat tests\07 tests\07.a "tests" "st2"
call scripts\gen-answer.bat tests\08 tests\08.a "tests" "st2"
call scripts\gen-answer.bat tests\09 tests\09.a "tests" "st2"
call scripts\gen-answer.bat tests\10 tests\10.a "tests" "st3"
call scripts\gen-answer.bat tests\11 tests\11.a "tests" "st3"
call scripts\gen-answer.bat tests\12 tests\12.a "tests" "st3"
call scripts\gen-answer.bat tests\13 tests\13.a "tests" "st3"
call scripts\gen-answer.bat tests\14 tests\14.a "tests" "st3"


# Gate workshop (MCP workflow)

Use list_problems to search the bank. Use get_problem_statement for candidates you have bank access to. Pass canonical algorithm IDs in tags and rating bounds in difficulty_min and difficulty_max. Keep only the description in search. Set semantic=true for similar indexed tasks. A false semantic flag in the result means Gate used text and tags.

1. Call get_workshop_capabilities for installed language IDs, grading modes and limits. Use list_organizations to find the teacher's organization. Create a problem, then inspect get_problem_draft. Gate imports and exports gfmt packages. Edit the working draft by component and let the build assign package paths.
2. Pass the last revision as expected_revision with each edit. On a conflict, reread the draft and the affected file before retrying. Write statement sections with upsert_statement and check preview_statement.
3. Configure checkers with set_checker and system headers such as testlib.h with set_library_file (auto_update=true).
4. Add solutions with upsert_solution (mark the main solution before generating answers). Add manual samples and generated tests through update_testset: a manual sample can include input and answer text; a generated test uses steps such as [{"generator":"gen","args":["100","1"]}]. For subtasks create groups first and use their IDs with test points.
5. Call build_problem. Use get_build_status after a timeout and get_build_diagnostics to locate the first failure. Fix the relevant component and build again. Add a ready package to a contest only when requested.

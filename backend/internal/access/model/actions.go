package accessmodel

type OrganizationAction string

const (
	OrganizationView          OrganizationAction = "view"
	OrganizationListMembers   OrganizationAction = "list_members"
	OrganizationCreate         OrganizationAction = "create"
	OrganizationInvite         OrganizationAction = "invite"
	OrganizationListShares     OrganizationAction = "list_shares"
	OrganizationListAllFolders OrganizationAction = "list_all_folders"
	OrganizationManage        OrganizationAction = "manage"
	OrganizationManageMembers OrganizationAction = "manage_members"
	OrganizationDelete        OrganizationAction = "delete"
	OrganizationJoin          OrganizationAction = "join"
	OrganizationRequestJoin   OrganizationAction = "request_join"
	OrganizationLeave         OrganizationAction = "leave"
)

type TeamAction string

const (
	TeamView   TeamAction = "view"
	TeamManage TeamAction = "manage"
	TeamDelete TeamAction = "delete"
	TeamLeave  TeamAction = "leave"
)

type ProblemAction string

const (
	ProblemView        ProblemAction = "view"
	ProblemUse         ProblemAction = "use"
	ProblemRead        ProblemAction = "read"
	ProblemEdit        ProblemAction = "edit"
	ProblemListMembers ProblemAction = "list_members"
	ProblemManage      ProblemAction = "manage"
	ProblemDelete      ProblemAction = "delete"
)

type ContestAction string

const (
	ContestView               ContestAction = "view"
	ContestViewProblems       ContestAction = "view_problems"
	ContestViewStatements     ContestAction = "view_statements"
	ContestViewTutorials      ContestAction = "view_tutorials"
	ContestModerate           ContestAction = "moderate"
	ContestManage             ContestAction = "manage"
	ContestDelete             ContestAction = "delete"
	ContestViewScoreboard         ContestAction = "view_scoreboard"
	ContestViewUnfrozenScoreboard ContestAction = "view_unfrozen_scoreboard"
	ContestListClarifications     ContestAction = "list_clarifications"
	ContestListSubmissions        ContestAction = "list_submissions"
	ContestListOwnSubmissions ContestAction = "list_own_submissions"
	ContestImportSubmissions  ContestAction = "import_submissions"
	ContestSubmit             ContestAction = "submit"
	ContestStartVirtual       ContestAction = "start_virtual"
	ContestDownloadPdfs       ContestAction = "download_pdfs"
)

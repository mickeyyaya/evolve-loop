package mainsource

type censusRow struct {
	hits        int
	disposition string
	proof       string
}

const (
	proofLaneStart  = "TestLaneStartRefIsIntegrationMainAtLocal"
	proofPushOnly   = "TestEveryShipDoorAtLocalRefusesBeforeAnyGitCallOfTheShip"
	proofHubPublish = "TestLaneShipAtLocalFastForwardsPlaneWithoutPush"
	proofHubCatchUp = "TestLaneShipAtLocalSkipsTheCatchUpAndComparesWithMain"
	proofHubAdmit   = "TestHubTarget_AdmitReadsMainWithNoFetchAndResumesAFastForwardableLanding"
	proofSync       = "TestEachSyncReaderAtLocalRunsNoRemoteCommand"
	proofCodeIndex  = "TestCodeRefresh_AtLocalMovesTheIndexToTheLocalMainWithNoFetch"
	proofRecovery   = "TestMovedMainAtLocalRunsNoProofAgainstOrigin"
	proofAhead      = "TestDefaultMainAhead_AtLocalCountsTheCommitsOfTheLocalMainPastTheBase"
	proofBase       = "TestBaseDivergenceProbe_AtLocalComparesWithTheLocalMainAndRunsNoRemoteCommand"
	proofMainsync   = "TestRun_AtLocalIsCurrentAndRunsNoRemoteCommand"
	proofCurate     = "TestInboxCurateAtLocalRunsNoGhCommand"
	proofSweep      = "TestPlanBranchSweepAtLocalRunsNoRemoteCommand"

	proofHeldBase = "TestHeldBaseAtLocalCopiesTheIntegrationMain"
	proofCut      = "TestLaneBatcherCutAtLocalCutsFromTheLocalMainWithNoFetch"
	proofPlaneOf  = "TestPlaneOfAtLocalIsCurrentAndRunsNoRemoteCommand"
	proofEnforce  = "TestEnforceStageAtLocalIsRefused"

	proofRatchetLocal  = "TestRatchetAndCheckpointAtLocalWriteNothingToGitHub"
	proofCloseoutLocal = "TestCloseoutPublishAtLocalLeavesThePlaneUntouched"
	proofPRLocal       = "TestPrVerbsRefuseAtLocal"
)

var readerRows = map[string]censusRow{
	"cmd/evolve/cmd_boundary_ratchet.go":          {3, "github-path", proofRatchetLocal},
	"cmd/evolve/cmd_boundary_ratchet_record.go":   {1, "github-path", proofRatchetLocal},
	"cmd/evolve/cmd_code_refresh.go":              {1, "github-path", proofCodeIndex},
	"cmd/evolve/cmd_loop_boot_refresh.go":         {3, "github-path", proofSync},
	"cmd/evolve/cmd_loop_dossiers.go":             {1, "github-path", proofCloseoutLocal},
	"cmd/evolve/cmd_loop_driver.go":               {2, "github-path", proofHeldBase},
	"cmd/evolve/cmd_loop_wavesync.go":             {2, "github-path", proofSync},
	"cmd/evolve/cmd_salvage.go":                   {1, "gc", ""},
	"cmd/evolve/cmd_syncmain.go":                  {4, "github-path", proofSync},
	"cmd/evolve/cmd_worktree_dev.go":              {2, "S2", ""},
	"cmd/evolve/main_ci_poll.go":                  {5, "S4", ""},
	"internal/cloudlaunch/repo.go":                {2, "not-main", ""},
	"internal/core/landed_main.go":                {2, "github-path", proofRecovery},
	"internal/core/resume_base.go":                {1, "github-path", proofAhead},
	"internal/core/ship_recovery.go":              {2, "github-path", proofRecovery},
	"internal/core/worktree.go":                   {5, "github-path", proofLaneStart},
	"internal/gc/archive.go":                      {1, "gc", ""},
	"internal/gc/branchsweep.go":                  {1, "gc", ""},
	"internal/gc/devworktrees.go":                 {2, "gc", ""},
	"internal/gc/remotesweep.go":                  {2, "gc", ""},
	"internal/gc/salvage_repack.go":               {6, "gc", ""},
	"internal/gc/salvage.go":                      {5, "gc", ""},
	"internal/gc/worktrees.go":                    {1, "gc", ""},
	"internal/gctest/gctest.go":                   {1, "gc", ""},
	"internal/integration/gitmain.go":             {1, "S1", ""},
	"internal/integration/lanebatcher.go":         {1, "github-path", proofCut},
	"internal/integration/mainsync.go":            {3, "S1", ""},
	"internal/integration/record.go":              {1, "github-path", proofCut},
	"internal/integration/sync.go":                {3, "github-path", proofPlaneOf},
	"internal/looppreflight/basedivergence.go":    {2, "github-path", proofBase},
	"internal/gittest/remotespy.go":               {1, "test-fixture", ""},
	"internal/mainsource/mainsource.go":           {3, "resolver", ""},
	"internal/mainsync/mainsync.go":               {2, "github-path", proofMainsync},
	"internal/marketplacepoll/marketplacepoll.go": {2, "release", ""},
	"internal/phases/ship/landing_intent.go":      {2, "github-path", proofHubCatchUp},
	"internal/phases/ship/landing/push.go":        {3, "github-path", proofHubPublish},
	"internal/phases/ship/landing/resume.go":      {1, "github-path", proofHubAdmit},
	"internal/phases/ship/landing/target.go":      {2, "github-path", proofHubAdmit},
	"internal/phases/ship/pushonly.go":            {2, "github-path", proofPushOnly},
	"internal/plane/hub.go":                       {1, "constant", ""},
	"internal/rollback/rollback.go":               {1, "release", ""},
	"internal/wtcheckpoint/prune.go":              {2, "gc", ""},
}

var writerRows = map[string]censusRow{
	"cmd/evolve/cmd_boundary_ratchet.go":            {3, "github-path", proofRatchetLocal},
	"cmd/evolve/cmd_branches.go":                    {2, "operator-read", ""},
	"cmd/evolve/cmd_checkpoint_verbs.go":            {1, "not-a-call", ""},
	"cmd/evolve/cmd_loop_wavesync.go":               {1, "S4", ""},
	"cmd/evolve/cmd_release_promote.go":             {1, "release", ""},
	"cmd/evolve/cmd_ship_pr.go":                     {1, "S1", ""},
	"cmd/evolve/cmd_status.go":                      {1, "operator-read", ""},
	"cmd/evolve/cmd_worktree_dev.go":                {1, "S2", ""},
	"cmd/evolve/cmdutil/gh.go":                      {2, "port", ""},
	"internal/ciwatch/classify_source.go":           {1, "S4", ""},
	"internal/ciwatch/ghfetcher.go":                 {2, "S4", ""},
	"internal/cli/gccmd/cmd_gc_devwt.go":            {3, "S2", ""},
	"internal/cli/inboxcmd/cmd_inbox_curator.go":    {1, "github-path", proofCurate},
	"internal/cli/landcmd/cmd_pr_boundary.go":       {1, "github-path", proofPRLocal},
	"internal/cli/landcmd/cmd_pr_window.go":         {1, "github-path", proofPRLocal},
	"internal/cli/landcmd/cmd_pr.go":                {1, "github-path", proofPRLocal},
	"internal/core/boot_preflight.go":               {1, "not-a-call", ""},
	"internal/gc/remotegh.go":                       {1, "github-path", proofSweep},
	"internal/gittest/remotespy.go":                 {2, "test-fixture", ""},
	"internal/gctest/gctest.go":                     {1, "not-a-call", ""},
	"internal/guards/ship.go":                       {1, "not-a-call", ""},
	"internal/integration/ghci.go":                  {2, "github-path", proofEnforce},
	"internal/integration/gitmain.go":               {1, "github-path", proofEnforce},
	"internal/integration/record.go":                {1, "github-path", proofEnforce},
	"internal/phases/ship/gitops.go":                {1, "release", ""},
	"internal/phases/ship/landing/landing.go":       {1, "not-a-call", ""},
	"internal/phases/ship/landing/push.go":          {2, "github-path", proofHubPublish},
	"internal/releasepreflight/releasepreflight.go": {1, "release", ""},
	"internal/rollback/rollback.go":                 {4, "release", ""},
	"internal/wtcheckpoint/push.go":                 {1, "github-path", proofRatchetLocal},
}

var doorRows = map[string]censusRow{
	"cmd/evolve/cmd_compose.go":               {1, "door", ""},
	"cmd/evolve/cmd_cycle.go":                 {1, "door", ""},
	"cmd/evolve/cmd_plan_and_execute.go":      {1, "name-check", ""},
	"cmd/evolve/cmd_ship.go":                  {1, "door", ""},
	"internal/cli/agentcmd/profiles.go":       {1, "name-check", ""},
	"internal/cli/phasecmd/phase.go":          {1, "door", ""},
	"internal/cli/phasecmd/serve_phase.go":    {1, "door", ""},
	"internal/cli/phasecmd/spec_phase.go":     {4, "door", ""},
	"internal/looppreflight/looppreflight.go": {1, "name-check", ""},
	"internal/phases/ship/ship.go":            {5, "door", ""},
}

var readerDispositions = []string{"S3a", "S3b", "S3c", "S3d", "S3e", "github-path", "resolver", "S1", "S2", "S4", "release", "gc", "constant", "not-main", "test-fixture"}

var writerDispositions = []string{"S3b", "S3c", "S3d", "S3e", "S3f", "github-path", "port", "S1", "S4", "S2", "release", "operator-read", "not-a-call", "test-fixture"}

var doorDispositions = []string{"door", "name-check"}

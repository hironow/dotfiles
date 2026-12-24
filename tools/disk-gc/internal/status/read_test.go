package status

import (
	"slices"
	"testing"
)

const taskXML = `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.6" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <Triggers><LogonTrigger><Enabled>true</Enabled></LogonTrigger></Triggers>
  <Principals><Principal id="Author"><UserId>HOST\ci</UserId><LogonType>S4U</LogonType></Principal></Principals>
  <Actions><Exec><Command>C:\tools\run-hidden.exe</Command><Arguments>x</Arguments></Exec></Actions>
</Task>`

func TestTheShapeOfATaskComesFromItsXML(t *testing.T) {
	logon, triggers, execute := ReadTaskShape(taskXML)
	if logon != "S4U" || execute != `C:\tools\run-hidden.exe` || !slices.Equal(triggers, []string{logonTrigger}) {
		t.Errorf("%q %q %q", logon, triggers, execute)
	}
	if logon, _, _ := ReadTaskShape("not xml"); logon != "" {
		t.Errorf("%q", logon)
	}
}

// Windows itself owns the users that carry no LogonType, and a task of one of
// them fires while nobody is signed in.
func TestATaskOfWindowsItselfCountsAsAServiceAccount(t *testing.T) {
	const own = `<Task><Principals><Principal><UserId>S-1-5-18</UserId></Principal></Principals></Task>`
	if logon, _, _ := ReadTaskShape(own); logon != "ServiceAccount" {
		t.Errorf("%q", logon)
	}
	const someone = `<Task><Principals><Principal><UserId>HOST\ci</UserId></Principal></Principals></Task>`
	if logon, _, _ := ReadTaskShape(someone); logon != `HOST\ci` {
		t.Errorf("%q", logon)
	}
}

// Only the order of the columns is the same in every language; the state and
// the times are written in the language of the machine.
func TestWhenATaskLastRanComesFromTheNumberedColumn(t *testing.T) {
	const line = `"NN","\dotfiles-runner-gc","2026/12/24 4:00:00","準備完了","対話型","2026/12/24 3:00:00","267009","a","b","c"`
	run := ReadTaskRun(line)
	if !run.Ran || run.Result != stillRunning || run.Last != "2026/12/24 3:00:00" ||
		run.Next != "2026/12/24 4:00:00" || run.State != "準備完了" {
		t.Errorf("%+v", run)
	}
	const never = `"NN","\t","N/A","x","y","N/A","267011","a","b","c"`
	if run := ReadTaskRun(never); run.Ran || run.Result != NeverRan {
		t.Errorf("%+v", run)
	}
	if run := ReadTaskRun("ERROR: the task is not there"); run.Ran {
		t.Error("an error reads as a run")
	}
}

func TestTheStateOfAServiceComesFromItsNumber(t *testing.T) {
	const query = "SERVICE_NAME: a\n        TYPE               : 10  WIN32_OWN_PROCESS\n" +
		"        STATE              : 4  RUNNING\n        WIN32_EXIT_CODE    : 0  (0x0)\n"
	const config = "[SC] QueryServiceConfig SUCCESS\n\n        TYPE               : 10  WIN32_OWN_PROCESS\n" +
		"        START_TYPE         : 4   DISABLED\n"
	state, start := ReadService(query, config)
	if state != "Running" || start != "Disabled" {
		t.Errorf("%q %q", state, start)
	}
	if state, start := ReadService("", ""); state != "" || start != "" {
		t.Errorf("%q %q", state, start)
	}
}

func TestTheIdentityOfARunnerComesFromItsConfig(t *testing.T) {
	name, url, err := ReadIdentity(`{"agentName": "win box", "gitHubUrl": "https://github.com/an-org"}`)
	if name != "win box" || url != "https://github.com/an-org" || err != nil {
		t.Errorf("%q %q %v", name, url, err)
	}
	if name, _, err := ReadIdentity("broken"); name != "" || err == nil {
		t.Errorf("%q %v", name, err)
	}
	// Half an identity is none: the name alone names no server to ask, and a
	// server alone names no runner to look for.
	for _, half := range []string{
		`{"agentName": "", "gitHubUrl": ""}`,
		`{"agentName": "win box", "gitHubUrl": ""}`,
		`{"agentName": "", "gitHubUrl": "https://github.com/an-org"}`,
	} {
		if name, url, err := ReadIdentity(half); name != "" || url != "" || err == nil {
			t.Errorf("%s: %q %q %v", half, name, url, err)
		}
	}
}

func TestAMarkBeforeTheFirstLetterIsNotPartOfTheText(t *testing.T) {
	const mark = "\ufeff"
	name, url, err := ReadIdentity(mark + `{"agentName": "win box", "gitHubUrl": "https://github.com/an-org"}`)
	if name != "win box" || url != "https://github.com/an-org" || err != nil {
		t.Errorf("%q %q %v", name, url, err)
	}
	if got := ReadHook(mark + "ACTIONS_RUNNER_HOOK_JOB_COMPLETED=C:\\repo\\gc.ps1\r\n"); got != `C:\repo\gc.ps1` {
		t.Errorf("%q", got)
	}
	if logon, _, execute := ReadTaskShape(mark + taskXML); logon != "S4U" || execute != `C:\tools\run-hidden.exe` {
		t.Errorf("%q %q", logon, execute)
	}
	const line = `"NN","\dotfiles-runner-gc","N/A","準備完了","対話型","2026/12/24 3:00:00","0","a","b","c"`
	if got := ReadTaskRun(mark + line); !got.Ran || got.Result != 0 {
		t.Errorf("%+v", got)
	}
	state, start := ReadService(mark+"        STATE              : 4  RUNNING\n", mark+"        START_TYPE         : 4   DISABLED\n")
	if state != "Running" || start != "Disabled" {
		t.Errorf("%q %q", state, start)
	}
}

func TestTheHookComesFromTheEnvOfTheInstall(t *testing.T) {
	const env = "A=1\r\nACTIONS_RUNNER_HOOK_JOB_COMPLETED=C:\\repo\\scripts\\gc.ps1\r\nB=2\r\n"
	if got := ReadHook(env); got != `C:\repo\scripts\gc.ps1` {
		t.Errorf("%q", got)
	}
	if got := ReadHook("A=1\n"); got != "" {
		t.Errorf("%q", got)
	}
}

func TestTheRunnersOfTheServerComeFromItsListing(t *testing.T) {
	got := ReadSeen("a\tonline\ttrue\nb\toffline\tfalse\n")
	if !slices.Equal(got, []Seen{{"a", "online", true}, {"b", "offline", false}}) {
		t.Errorf("%v", got)
	}
	if got := ReadSeen("an error\n"); got != nil {
		t.Errorf("%v", got)
	}
}

// A page of the listing is an object around the array, so several pages never
// make one JSON text; gh is asked for the fields instead.
func TestTheServerIsAskedForTheFieldsOfEveryPage(t *testing.T) {
	got := Ask("https://github.com/an-org")
	if !slices.Contains(got, "--paginate") || !slices.Contains(got, "orgs/an-org/actions/runners") {
		t.Errorf("%q", got)
	}
}

func TestWhatIsLeftOnTheDiskComesFromDf(t *testing.T) {
	const out = "Filesystem      Size  Used Avail Use% Mounted on\n/dev/sdc       1007G   40G  916G   5% /\n"
	if got, want := ReadDisk(out), "40G used, 916G free (5%)"; got != want {
		t.Errorf("%q", got)
	}
	if got := ReadDisk(""); got != "unknown" {
		t.Errorf("%q", got)
	}
}

func TestANumberAndAListComeBackAsCounts(t *testing.T) {
	if got := CountLines("a\n\nb\n"); got != 2 {
		t.Errorf("%d", got)
	}
	if got := ReadCount(" 3\n"); got != 3 {
		t.Errorf("%d", got)
	}
	if got := ReadCount("pgrep: no match"); got != 0 {
		t.Errorf("%d", got)
	}
}

func TestADistroCountsAsRunningOnlyUnderItsWholeName(t *testing.T) {
	const listed = "Ubuntu-26.04\r\nOther\r\n"
	if !Running(listed, "Ubuntu-26.04") || Running(listed, "Ubuntu") {
		t.Error("the name is read as a part")
	}
}

func TestTheRunnersOfOneSideTravelToTheSideThatAsksTheServer(t *testing.T) {
	want := []Local{
		{Name: "a runner", URL: "https://github.com/an-org", Up: true, Restart: "just x"},
		{Name: "b", URL: "https://github.com/an-org/a-repo", Up: false, Restart: "systemctl restart y"},
	}
	got := ReadIdentities(Identities(want))
	if !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
	if got := ReadIdentities("junk\n\n"); got != nil {
		t.Errorf("%v", got)
	}
}

// A task of Windows itself carries no principal at all.
func TestATaskWithoutAPrincipalIsRead(t *testing.T) {
	const bare = `<Task><Triggers><LogonTrigger/></Triggers><Actions><Exec><Command>x.exe</Command></Exec></Actions></Task>`
	logon, triggers, execute := ReadTaskShape(bare)
	if logon != "" || execute != "x.exe" || !slices.Equal(triggers, []string{logonTrigger}) {
		t.Errorf("%q %q %q", logon, triggers, execute)
	}
}

// schtasks writes more columns than this reads, and a line that stops before
// the result says nothing.
func TestALineWithoutTheResultColumnIsNoAnswer(t *testing.T) {
	const short = `"N","\t","N/A","x","y","N/A"`
	if run := ReadTaskRun(short); run.Ran || run.Result != NeverRan {
		t.Errorf("%+v", run)
	}
	const exactly = `"N","\t","N/A","x","y","N/A","0"`
	if run := ReadTaskRun(exactly); !run.Ran || run.Result != 0 {
		t.Errorf("%+v", run)
	}
}

func TestOnlyALineThatCarriesSomethingIsCounted(t *testing.T) {
	if got := CountLines("a\nb\n"); got != 2 {
		t.Errorf("%d", got)
	}
	if got := CountLines("\n  \n"); got != 0 {
		t.Errorf("%d", got)
	}
}

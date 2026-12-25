package status

import (
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"

	json "github.com/goccy/go-json"
)

// NeverRan is 0x41303, SCHED_S_TASK_HAS_NOT_RUN, which Task Scheduler reports
// for a task that has never run since it was registered. The time beside it is
// written in the language of the machine, so this number is the only answer
// that holds everywhere.
const NeverRan = 267011

// ReadTask puts together what schtasks answered about one task: known says
// that it knows the name at all, shape is the XML of the task, and runs the
// line about its runs.
func ReadTask(name string, known bool, shape, runs string) Task {
	task := Task{Name: name, Registered: known}
	if known {
		var err error
		if task.Logon, task.Triggers, task.Execute, err = ReadTaskShape(shape); err != nil {
			task.Unread = err.Error()
		}
	}
	run := ReadTaskRun(runs)
	task.Ran, task.Result, task.Last, task.Next, task.State = run.Ran, run.Result, run.Last, run.Next, run.State
	return task
}

// ReadTaskShape reads the XML of a task: how it signs in, what fires it, and
// the program it starts. The declaration says UTF-16, but schtasks writes the
// XML in the code page of Windows, so a letter of a user name may be no UTF-8.
// Such a letter is replaced: only that name carries one, and it is not judged.
func ReadTaskShape(text string) (logon string, triggers []string, execute string, err error) {
	var task struct {
		Triggers struct {
			Any []struct {
				XMLName xml.Name
			} `xml:",any"`
		} `xml:"Triggers"`
		Principals struct {
			Principal []struct {
				UserID    string `xml:"UserId"`
				LogonType string `xml:"LogonType"`
			} `xml:"Principal"`
		} `xml:"Principals"`
		Actions struct {
			Exec []struct {
				Command string `xml:"Command"`
			} `xml:"Exec"`
		} `xml:"Actions"`
	}
	if _, after, found := strings.Cut(text, "?>"); found {
		text = after
	}
	if err := xml.Unmarshal([]byte(strings.ToValidUTF8(text, "?")), &task); err != nil {
		return "", nil, "", err
	}
	for _, trigger := range task.Triggers.Any {
		triggers = append(triggers, trigger.XMLName.Local)
	}
	if len(task.Principals.Principal) > 0 {
		logon = principalOf(task.Principals.Principal[0].LogonType, task.Principals.Principal[0].UserID)
	}
	if len(task.Actions.Exec) > 0 {
		execute = task.Actions.Exec[0].Command
	}
	return logon, triggers, execute, nil
}

// principalOf reads how a task signs in. The users that Windows itself owns
// carry no LogonType, and a task of one of them fires while nobody is signed
// in.
func principalOf(logon, user string) string {
	if logon != "" {
		return logon
	}
	for _, account := range []string{"S-1-5-18", "S-1-5-19", "S-1-5-20", "SYSTEM", "LOCALSERVICE", "NETWORKSERVICE"} {
		if strings.EqualFold(user, account) {
			return "ServiceAccount"
		}
	}
	return user
}

// TaskRun is what Task Scheduler says about the runs of one task.
type TaskRun struct {
	Ran               bool
	Result            int
	Last, Next, State string
}

// ReadTaskRun reads the line that `schtasks /fo CSV /v` writes about one task.
// Only the order of the columns is the same in every language, so the result
// is read as a number and the rest is only shown. schtasks gives the 32 bits
// of the result a sign, which the documents of Windows do not.
func ReadTaskRun(text string) TaskRun {
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	const columns = 7
	for {
		record, err := reader.Read()
		if err != nil {
			return TaskRun{Result: NeverRan}
		}
		if len(record) < columns {
			continue
		}
		result, err := strconv.Atoi(strings.TrimSpace(record[6]))
		if err != nil {
			continue
		}
		if result < 0 {
			result += 1 << 32
		}
		return TaskRun{Ran: result != NeverRan, Result: result, Last: record[5], Next: record[2], State: record[3]}
	}
}

// ReadService reads the state and the way a service starts out of what `sc`
// answered. Both carry a number that no language changes.
func ReadService(query, config string) (state, startType string) {
	states := map[int]string{
		1: "Stopped", 2: "Starting", 3: "Stopping", 4: "Running", 5: "Continuing", 6: "Pausing", 7: "Paused",
	}
	starts := map[int]string{0: "Boot", 1: "System", 2: "Automatic", 3: "Manual", 4: "Disabled"}
	return numbered(query, "STATE", states), numbered(config, "START_TYPE", starts)
}

// numbered finds the line of a field of sc and reads the number on it. The
// word beside the number is in the language of the machine.
func numbered(text, field string, names map[int]string) string {
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.Contains(line, field) {
			continue
		}
		for _, word := range strings.Fields(line[strings.Index(line, ":")+1:]) {
			if number, err := strconv.Atoi(word); err == nil {
				return names[number]
			}
		}
	}
	return ""
}

// ReadIdentity reads the name and the owner of a runner out of its .runner
// file.
func ReadIdentity(text string) (name, url string, err error) {
	var config struct {
		AgentName string `json:"agentName"`
		GitHubURL string `json:"gitHubUrl"`
	}
	if err := json.Unmarshal([]byte(WithoutMark(text)), &config); err != nil {
		return "", "", fmt.Errorf("it is no .runner of a runner: %w", err)
	}
	if config.AgentName == "" || config.GitHubURL == "" {
		return "", "", errors.New("it names no runner and no server")
	}
	return config.AgentName, config.GitHubURL, nil
}

// WithoutMark drops the byte order mark that .NET and PowerShell write before
// the first letter of a file. A reader that keeps it reads nothing at all.
func WithoutMark(text string) string { return strings.TrimPrefix(text, "\ufeff") }

// ReadHook finds the hook of a job that ended in the .env of an install.
func ReadHook(text string) string {
	const key = "ACTIONS_RUNNER_HOOK_JOB_COMPLETED="
	for line := range strings.SplitSeq(WithoutMark(text), "\n") {
		if after, found := strings.CutPrefix(strings.TrimSpace(line), key); found {
			return strings.TrimRight(after, "\r")
		}
	}
	return ""
}

// Ask is what gh is asked for one listing. One page of a listing is an object
// around the array, so several pages do not make one JSON text; the fields
// come out one line each instead.
func Ask(url string) []string {
	return []string{"api", "--paginate", Endpoint(url), "--jq", `.runners[] | [.name, .status, (.busy|tostring)] | @tsv`}
}

// ReadSeen reads the runners that the server listed.
func ReadSeen(text string) (seen []Seen) {
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(fields) != 3 || fields[0] == "" {
			continue
		}
		seen = append(seen, Seen{fields[0], fields[1], fields[2] == "true"})
	}
	return seen
}

// ReadDisk reads what df said about the root of a Linux side. The first line
// is the heading, in the language of the machine.
func ReadDisk(text string) string {
	_, answer, _ := strings.Cut(text, "\n")
	fields := strings.Fields(answer)
	if len(fields) < 6 {
		return "unknown"
	}
	return fields[2] + " used, " + fields[3] + " free (" + fields[4] + ")"
}

// CountLines counts the lines of an answer that carry anything.
func CountLines(text string) (found int) {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) != "" {
			found++
		}
	}
	return found
}

// ReadCount reads a number that a program wrote on its own.
func ReadCount(text string) int {
	count, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0
	}
	return count
}

// Running says whether wsl.exe listed the distro among the ones it has
// started. wsl.exe writes UTF-16, so the caller strips the zero bytes.
func Running(text, distro string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == distro {
			return true
		}
	}
	return false
}

// Identities renders the runners of one side for the side that asks the
// server, one line each. How to restart one is not in it: the command depends
// on the side where a person reads it.
func Identities(locals []Local) string {
	var out strings.Builder
	for _, local := range locals {
		out.WriteString(local.Name + "\t" + local.URL + "\t" + strconv.FormatBool(local.Up) + "\n")
	}
	return out.String()
}

// ReadIdentities reads back what Identities wrote in the distro.
func ReadIdentities(text, distro string) (locals []Local) {
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(fields) != 3 || fields[0] == "" {
			continue
		}
		name, url := fields[0], fields[1]
		locals = append(locals, Local{
			Name: name, URL: url, Up: fields[2] == "true",
			Restart: "wsl -d " + distro + " -u root -e systemctl restart " + Unit(name, url),
		})
	}
	return locals
}

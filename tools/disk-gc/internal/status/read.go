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

// ReadTaskShape reads the XML of a task: how it signs in, what fires it, and
// the program it starts. Task Scheduler writes the XML as UTF-16, so the
// caller strips the zero bytes and the declaration keeps a charset that this
// reader lets through.
func ReadTaskShape(text string) (logon string, triggers []string, execute string) {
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
	// The declaration says UTF-16, which the caller already turned into the
	// bytes of its letters, so it goes before the reading starts.
	if _, after, found := strings.Cut(text, "?>"); found {
		text = after
	}
	if err := xml.Unmarshal([]byte(text), &task); err != nil {
		return "", nil, ""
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
	return logon, triggers, execute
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
// is read as a number and the rest is only shown.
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

// ReadDisk reads what df said about the root of a Linux side.
func ReadDisk(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || fields[0] == "Filesystem" {
			continue
		}
		return fields[2] + " used, " + fields[3] + " free (" + fields[4] + ")"
	}
	return "unknown"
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
// server, one line each.
func Identities(locals []Local) string {
	var out strings.Builder
	for _, local := range locals {
		out.WriteString(local.Name + "\t" + local.URL + "\t" + strconv.FormatBool(local.Up) + "\t" + local.Restart + "\n")
	}
	return out.String()
}

// ReadIdentities reads back what Identities wrote.
func ReadIdentities(text string) (locals []Local) {
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(fields) != 4 || fields[0] == "" {
			continue
		}
		locals = append(locals, Local{Name: fields[0], URL: fields[1], Up: fields[2] == "true", Restart: fields[3]})
	}
	return locals
}

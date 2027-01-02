package aitools

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

const (
	rtkSwitch    = "RTK_TELEMETRY_DISABLED"
	beaconSwitch = "HEADROOM_BEACON"
	doNotTrack   = "DO_NOT_TRACK"
)

// TelemetryOff are the variables that turn the telemetry of rtk and headroom
// off, as NAME=value. headroom has two: its own, and DO_NOT_TRACK, which many
// tools honour. Its beacon sends on any value but "off", so neither stands in
// for the other.
func TelemetryOff() []string {
	return []string{rtkSwitch + "=1", beaconSwitch + "=off", doNotTrack + "=1"}
}

// TelemetryVariables are the names of TelemetryOff.
func TelemetryVariables() []string {
	var names []string
	for _, pair := range TelemetryOff() {
		name, _, _ := strings.Cut(pair, "=")
		names = append(names, name)
	}
	return names
}

func lacking(environment []string) []string {
	return slices.DeleteFunc(TelemetryOff(), func(pair string) bool {
		name, value, _ := strings.Cut(pair, "=")
		return homes.Value(environment, name) == value
	})
}

func lackingBesidesOwn(environment []string) (missing []string, own bool) {
	own = slices.ContainsFunc(environment, func(pair string) bool {
		return strings.HasPrefix(pair, doNotTrack+"=") && pair != doNotTrack+"=1"
	})
	missing = lacking(environment)
	if own {
		missing = slices.DeleteFunc(missing, func(pair string) bool { return pair == doNotTrack+"=1" })
	}
	return missing, own
}

func syncFor(folders ...string) string {
	if slices.ContainsFunc(folders, func(folder string) bool { return folder != ".claude" }) {
		return "just sync-agents all"
	}
	return "just sync-agents"
}

// telemetry looks for the switches in every place a process gets its
// environment from.
func (f Facts) telemetry(claude []settings) []machine.Finding {
	const name = "telemetry"
	var gaps []string
	if missing := lacking(f.Env); len(missing) > 0 {
		gaps = append(gaps, "this shell lacks "+strings.Join(missing, ", ")+" (mise env)")
	}
	for _, home := range claude {
		missing, own := lackingBesidesOwn(home.env)
		if len(missing) > 0 {
			gaps = append(gaps, "~/"+home.folder+" lacks "+strings.Join(missing, ", ")+" ("+syncFor(home.folder)+")")
		}
		if own {
			gaps = append(gaps, "~/"+home.folder+" has its own "+doNotTrack+" (to get "+doNotTrack+"=1 back, take the key out of ~/"+
				home.folder+"/settings.sync-local.json, then "+syncFor(home.folder)+")")
		}
	}
	places := []string{"this shell"}
	if len(claude) > 0 {
		places = append(places, fmt.Sprintf("%d Claude home(s)", len(claude)))
	}
	if f.Host.OS == machine.Windows {
		// harden-env writes DO_NOT_TRACK only where the User has none (ADR-0110).
		missing, own := lackingBesidesOwn(f.UserEnv)
		if len(f.UnreadableUserEnv) > 0 {
			gaps = append(gaps, "cannot read Windows User env: "+strings.Join(f.UnreadableUserEnv, ", "))
			missing = slices.DeleteFunc(missing, func(pair string) bool {
				key, _, _ := strings.Cut(pair, "=")
				return slices.Contains(f.UnreadableUserEnv, key)
			})
		}
		if len(missing) > 0 {
			gaps = append(gaps, "Windows User env lacks "+strings.Join(missing, ", ")+" (just harden-env)")
		}
		if own {
			gaps = append(gaps, "Windows User env has its own "+doNotTrack+", which just harden-env leaves alone (delete the variable first to get "+doNotTrack+"=1 back)")
		}
		places = append(places, "the Windows User env")
	}
	if len(gaps) > 0 {
		return one(report.Warn, name, strings.Join(gaps, "; "))
	}
	return one(report.OK, name, "off switches set in "+strings.Join(places, " and "))
}

func (f Facts) rtkTelemetry() []machine.Finding {
	const name = "rtk-telemetry"
	if len(f.Rtk.Paths) == 0 {
		return nil
	}
	status := ""
	if f.RtkTelemetry.Worked() {
		status = f.RtkTelemetry.Stdout
	}
	enabled := regexp.MustCompile(`(?m)^\s*enabled:\s*(\S+)`).FindStringSubmatch(status)
	switch {
	case enabled == nil:
		return one(report.Warn, name, "cannot read `rtk telemetry status`")
	case enabled[1] != "no":
		return one(report.Warn, name, "rtk reports it on: rtk telemetry disable")
	case homes.Value(f.Env, rtkSwitch) == "1" && !strings.Contains(status, rtkSwitch):
		return one(report.Warn, name, "off, but this rtk no longer reports honouring "+rtkSwitch+
			": find its switch (rtk telemetry --help) before consent turns it on")
	}
	return one(report.OK, name, "off by rtk's own account")
}

func (f Facts) headroomTelemetry() []machine.Finding {
	const name = "headroom-telemetry"
	if len(f.Headroom.Paths) == 0 {
		return nil
	}
	var said struct {
		Beacon *bool `json:"beacon_enabled"`
	}
	err := json.Unmarshal([]byte(f.HeadroomTelemetry.Stdout), &said)
	switch {
	case !f.HeadroomTelemetry.Worked() || err != nil || said.Beacon == nil:
		return one(report.Warn, name, "cannot read `headroom telemetry --json`")
	case !*said.Beacon:
		return one(report.OK, name, "beacon off by headroom's own account")
	case homes.Value(f.Env, beaconSwitch) == "off":
		return one(report.Warn, name, "headroom reports its beacon on although "+beaconSwitch+"=off: find its switch (headroom telemetry)")
	}
	return one(report.Warn, name, "headroom reports its beacon on: "+beaconSwitch+"=off (mise env)")
}

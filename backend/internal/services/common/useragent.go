package common

import (
	"regexp"
	"strings"
)

// Ported from backend/utils/user-agent.ts.

type browserPattern struct {
	name    string
	pattern *regexp.Regexp
}

type osPattern struct {
	name           string
	pattern        *regexp.Regexp
	versionPattern *regexp.Regexp
}

var browserPatterns = []browserPattern{
	{"Edge", regexp.MustCompile(`Edg(?:e|A|iOS)?/(\d+)`)},
	{"Chrome", regexp.MustCompile(`Chrome/(\d+)`)},
	{"Firefox", regexp.MustCompile(`Firefox/(\d+)`)},
	{"Safari", regexp.MustCompile(`Version/(\d+).*Safari`)},
	{"Opera", regexp.MustCompile(`(?:Opera|OPR)/(\d+)`)},
	{"IE", regexp.MustCompile(`(?:MSIE |rv:)(\d+)`)},
}

var osPatterns = []osPattern{
	{"Windows 11", regexp.MustCompile(`Windows NT 10\.0.*Win64`), nil},
	{"Windows 10", regexp.MustCompile(`Windows NT 10\.0`), nil},
	{"Windows 8.1", regexp.MustCompile(`Windows NT 6\.3`), nil},
	{"Windows 8", regexp.MustCompile(`Windows NT 6\.2`), nil},
	{"Windows 7", regexp.MustCompile(`Windows NT 6\.1`), nil},
	{"macOS", regexp.MustCompile(`Mac OS X (\d+[._]\d+)`), regexp.MustCompile(`Mac OS X (\d+[._]\d+)`)},
	{"iOS", regexp.MustCompile(`iPhone|iPad|iPod`), regexp.MustCompile(`OS (\d+[._]\d+)`)},
	{"Android", regexp.MustCompile(`Android`), regexp.MustCompile(`Android (\d+(?:\.\d+)?)`)},
	{"Linux", regexp.MustCompile(`Linux`), nil},
	{"Chrome OS", regexp.MustCompile(`CrOS`), nil},
}

// DeviceDisplayName returns a short human identifier like
// "Chrome 120 on Windows 11" (ports getDeviceDisplayName).
func DeviceDisplayName(userAgent string) string {
	if userAgent == "" {
		return "Unknown Device"
	}

	browser, browserVersion := "Unknown", ""
	for _, bp := range browserPatterns {
		if m := bp.pattern.FindStringSubmatch(userAgent); m != nil {
			browser = bp.name
			if len(m) > 1 {
				browserVersion = m[1]
			}
			break
		}
	}

	osName, osVersion := "Unknown", ""
	for _, op := range osPatterns {
		if op.pattern.MatchString(userAgent) {
			osName = op.name
			if op.versionPattern != nil {
				if m := op.versionPattern.FindStringSubmatch(userAgent); len(m) > 1 {
					osVersion = strings.ReplaceAll(m[1], "_", ".")
				}
			}
			break
		}
	}

	browserDisplay := browser
	if browserVersion != "" {
		browserDisplay = browser + " " + browserVersion
	}
	osDisplay := osName
	if osVersion != "" && !strings.Contains(osName, osVersion) {
		osDisplay = osName + " " + osVersion
	}
	return browserDisplay + " on " + osDisplay
}

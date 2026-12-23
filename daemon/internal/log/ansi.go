package log

import "os"

const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiGray   = "\x1b[90m"
)

func stdoutIsTTY() bool {
	return streamIsTTY(os.Stdout)
}

// StdoutIsTTY reports whether stdout is an interactive terminal.
func StdoutIsTTY() bool {
	return stdoutIsTTY()
}

func streamIsTTY(f *os.File) bool {
	stat, err := f.Stat()
	if err != nil {
		return false
	}
	return (stat.Mode() & os.ModeCharDevice) != 0
}

func levelColor(level string) string {
	switch level {
	case "DEBUG":
		return ansiGray
	case "WARN", "WARNING":
		return ansiYellow
	case "ERROR":
		return ansiRed
	default:
		return ansiGreen
	}
}

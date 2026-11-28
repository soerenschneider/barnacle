package internal

const PlanFormatVersion = "0.0.1"

// Set via ldflags at build time, see Makefile.
var (
	BuildVersion = "dev"
	CommitHash   = "unknown"
)

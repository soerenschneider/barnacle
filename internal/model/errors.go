package model

import "errors"

var (
	ErrAuthFailed = errors.New("failed to authorize")
	ErrNoMatch    = errors.New("no match found")
)

var (
	ErrFfprobeNotInstalled = errors.New("ffprobe is not installed or not found in PATH")
	ErrInvalidArgument     = errors.New("invalid argument")
	ErrNoMovePlanned       = errors.New("no move planned for file")
	ErrFailedToMove        = errors.New("failed to move file")
	ErrNotFound            = errors.New("no results for query")
)

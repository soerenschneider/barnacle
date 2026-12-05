package audit

type DisabledAudit struct{}

func (a *DisabledAudit) AddDirCreated(_ string) {
}

func (a *DisabledAudit) AddFilesMoved(_ FileMove) {
}

func (a *DisabledAudit) AddFilesDeleted(_ string) {
}

func (a *DisabledAudit) AddFilesTrashed(_ FileMove) {
}

func (a *DisabledAudit) IsAuditIdentical(_ string) bool {
	return true
}

func (a *DisabledAudit) Write(_ string) (string, error) {
	return "", nil
}

func (a *DisabledAudit) AddError(_ error) {
}

func (a *DisabledAudit) IsEmpty() bool {
	return true
}

package policy

import "fmt"

type InboxHubFilesStage string

const InboxHubFilesStageKey = "inbox.curator.hub_files.stage"

const (
	InboxHubFilesOff     InboxHubFilesStage = "off"
	InboxHubFilesShadow  InboxHubFilesStage = "shadow"
	InboxHubFilesEnforce InboxHubFilesStage = "enforce"
)

var inboxHubFilesStages = []InboxHubFilesStage{InboxHubFilesOff, InboxHubFilesShadow, InboxHubFilesEnforce}

type InboxHubFilesPolicy struct {
	Stage InboxHubFilesStage `json:"stage,omitempty"`
}

func (h *InboxHubFilesPolicy) validate() error {
	if h == nil || h.Stage == "" {
		return nil
	}
	for _, stage := range inboxHubFilesStages {
		if h.Stage == stage {
			return nil
		}
	}
	return fmt.Errorf("hub_files.stage: %q is not one of %v", h.Stage, inboxHubFilesStages)
}

func (p Policy) InboxHubFilesStage() InboxHubFilesStage {
	if p.Inbox == nil || p.Inbox.Curator == nil || p.Inbox.Curator.HubFiles == nil || p.Inbox.Curator.HubFiles.Stage == "" {
		return InboxHubFilesShadow
	}
	return p.Inbox.Curator.HubFiles.Stage
}

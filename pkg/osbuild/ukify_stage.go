package osbuild

type UkifyStageOptions struct {
	Filename  string   `json:"filename"`
	Linux     string   `json:"linux"`
	Stub      string   `json:"stub"`
	OSRelease string   `json:"os_release"`
	Initrd    []string `json:"initrd,omitempty"`
	Cmdline   *string  `json:"cmdline,omitempty"`
	Uname     string   `json:"uname,omitempty"`
}

func (UkifyStageOptions) isStageOptions() {}

// UkifyStageInputs maps the names used in input URLs to osbuild inputs.
type UkifyStageInputs map[string]Input

func (UkifyStageInputs) isStageInputs() {}

// NewUkifyStage assembles a Unified Kernel Image from its inputs.
func NewUkifyStage(options *UkifyStageOptions, inputs UkifyStageInputs) *Stage {
	return &Stage{
		Type:    "org.osbuild.ukify",
		Inputs:  inputs,
		Options: options,
	}
}

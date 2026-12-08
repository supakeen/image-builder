package osbuild_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/osbuild/image-builder/pkg/osbuild"
)

func TestNewUkifyStage(t *testing.T) {
	cmdline := "root=UUID=test console=ttyS0"
	stage := osbuild.NewUkifyStage(&osbuild.UkifyStageOptions{
		Filename:  "/EFI/Linux/test.efi",
		Linux:     "input://tree/usr/lib/modules/test/vmlinuz",
		Stub:      "input://tree/usr/lib/systemd/boot/efi/linuxx64.efi.stub",
		OSRelease: "input://tree/usr/lib/os-release",
		Initrd:    []string{"input://tree/early.cpio", "input://initramfs/initrd.img"},
		Cmdline:   &cmdline,
		Uname:     "test",
	}, osbuild.UkifyStageInputs{
		"tree":      osbuild.NewTreeInput("name:kernel"),
		"initramfs": osbuild.NewFilesInput(osbuild.NewFilesInputPipelineObjectRef("initramfs", "initrd.img", nil)),
	})

	data, err := json.Marshal(stage)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"type": "org.osbuild.ukify",
		"inputs": {
			"tree": {
				"type": "org.osbuild.tree",
				"origin": "org.osbuild.pipeline",
				"references": ["name:kernel"]
			},
			"initramfs": {
				"type": "org.osbuild.files",
				"origin": "org.osbuild.pipeline",
				"references": {"name:initramfs": {"file": "initrd.img"}}
			}
		},
		"options": {
			"filename": "/EFI/Linux/test.efi",
			"linux": "input://tree/usr/lib/modules/test/vmlinuz",
			"stub": "input://tree/usr/lib/systemd/boot/efi/linuxx64.efi.stub",
			"os_release": "input://tree/usr/lib/os-release",
			"initrd": ["input://tree/early.cpio", "input://initramfs/initrd.img"],
			"cmdline": "root=UUID=test console=ttyS0",
			"uname": "test"
		}
	}`, string(data))
}

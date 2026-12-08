package manifest

import (
	"fmt"

	"github.com/osbuild/image-builder/pkg/osbuild"
)

// UKIImage assembles a UKI from the kernel and initramfs in a UKI build tree.
type UKIImage struct {
	Base
	tree      *UKI
	Initramfs *CPIO
}

func NewUKIImage(build Build, tree *UKI) *UKIImage {
	p := &UKIImage{Base: NewBase("uki-image", build), tree: tree}
	tree.imagePipeline = p
	build.addDependent(p)
	return p
}

func (p *UKIImage) getBuildPackages(Distro) ([]string, error) {
	return []string{"systemd-ukify"}, nil
}

func (p *UKIImage) serialize() (osbuild.Pipeline, error) {
	if p.tree.depsolved == nil {
		return osbuild.Pipeline{}, fmt.Errorf("UKIImage: source tree serialization not started")
	}
	pipeline, err := p.Base.serialize()
	if err != nil {
		return pipeline, err
	}
	kernel, err := p.tree.depsolved.Transactions.FindPackage(p.tree.KernelName)
	if err != nil {
		return pipeline, err
	}
	var stubArch string
	switch kernel.Arch {
	case "x86_64":
		stubArch = "x64"
	case "aarch64":
		stubArch = "aa64"
	default:
		return pipeline, fmt.Errorf("ukify: unsupported kernel architecture %q", kernel.Arch)
	}
	pipeline.AddStage(osbuild.NewMkdirStage(&osbuild.MkdirStageOptions{
		Paths: []osbuild.MkdirStagePath{{Path: ukiOutputDir, Parents: true, ExistOk: true}},
	}))
	// ukify's @file syntax uses a filesystem path. The tree input is mounted
	// here by osbuild, including a cmdline supplied by a package.
	cmdline := "@/run/osbuild/inputs/tree/etc/kernel/cmdline"
	initrd := "input://tree/boot/initramfs.img"
	inputs := osbuild.UkifyStageInputs{"tree": osbuild.NewTreeInput("name:" + p.tree.Name())}
	if p.Initramfs != nil {
		initrd = "input://initramfs/" + p.Initramfs.Filename()
		inputs["initramfs"] = osbuild.NewFilesInput(osbuild.NewFilesInputPipelineObjectRef(p.Initramfs.Name(), p.Initramfs.Filename(), nil))
	}
	pipeline.AddStage(osbuild.NewUkifyStage(&osbuild.UkifyStageOptions{
		Filename:  ukiOutputDir + "/uki.efi",
		Linux:     "input://tree/usr/lib/modules/" + p.tree.kernelVer + "/vmlinuz",
		Stub:      "input://tree/usr/lib/systemd/boot/efi/linux" + stubArch + ".efi.stub",
		OSRelease: "input://tree/usr/lib/os-release",
		Initrd:    []string{initrd},
		Cmdline:   &cmdline,
		Uname:     p.tree.kernelVer,
	}, inputs))
	return pipeline, nil
}

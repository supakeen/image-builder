package manifest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/osbuild/image-builder/internal/testdisk"
	"github.com/osbuild/image-builder/pkg/arch"
	"github.com/osbuild/image-builder/pkg/depsolvednf"
	"github.com/osbuild/image-builder/pkg/osbuild"
	"github.com/osbuild/image-builder/pkg/platform"
	"github.com/osbuild/image-builder/pkg/rpmmd"
)

func TestUKIStrategy(t *testing.T) {
	var defaultPipeline osbuild.Pipeline
	for _, strategy := range []UKIStrategy{"", UKIStrategyKernelInstall} {
		t.Run(string(strategy), func(t *testing.T) {
			os := NewTestOS()
			uki := NewUKI(os.BuildPipeline(), nil)
			uki.KernelName = "kernel"
			uki.Strategy = strategy
			_, err := uki.getPackageSetChain(DISTRO_NULL)
			require.NoError(t, err)
			err = uki.serializeStart(Inputs{Depsolved: depsolvednf.DepsolveResult{Transactions: depsolvednf.TransactionList{{{
				Name: "kernel", Repo: &rpmmd.RepoConfig{Id: "repo"}, Checksum: rpmmd.Checksum{Type: "sha256", Value: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			}}}}})
			require.NoError(t, err)
			defer uki.serializeEnd()
			pipeline, err := uki.serialize()
			require.NoError(t, err)
			require.Len(t, pipeline.Stages, 3)
			assert.Equal(t, "org.osbuild.mkdir", pipeline.Stages[0].Type)
			assert.Equal(t, "org.osbuild.copy", pipeline.Stages[1].Type)
			copyOptions := pipeline.Stages[1].Options.(*osbuild.CopyStageOptions)
			require.Len(t, copyOptions.Paths, 2)
			assert.Equal(t, "tree:///etc/kernel/entry-token", copyOptions.Paths[1].To)
			assert.Contains(t, uki.getInline(), "ffffffffffffffffffffffffffffffff\n")
			assert.Equal(t, "org.osbuild.rpm", pipeline.Stages[2].Type)
			rpmOptions := pipeline.Stages[2].Options.(*osbuild.RPMStageOptions)
			assert.Equal(t, "/boot", rpmOptions.KernelInstallEnv.BootRoot)
			assert.NotEmpty(t, rpmOptions.KernelInstallEnv.MachineID)
			assert.NotEqual(t, "ffffffffffffffffffffffffffffffff", rpmOptions.KernelInstallEnv.MachineID)
			if strategy == "" {
				defaultPipeline = pipeline
			} else {
				assert.Equal(t, defaultPipeline, pipeline)
			}
		})
	}

	os := NewTestOS()
	uki := NewUKI(os.BuildPipeline(), nil)
	uki.KernelName = "kernel"
	uki.Strategy = "unknown"
	_, err := uki.getPackageSetChain(DISTRO_NULL)
	require.ErrorContains(t, err, `unsupported UKI strategy "unknown"`)
	err = uki.serializeStart(Inputs{Depsolved: depsolvednf.DepsolveResult{Transactions: depsolvednf.TransactionList{rpmmd.PackageList{{Name: "kernel"}}}}})
	require.ErrorContains(t, err, `unsupported UKI strategy "unknown"`)
}

func TestUKIKernelSelectionAndRelease(t *testing.T) {
	pf := &platform.Data{Arch: arch.ARCH_AARCH64, BootFiles: []platform.BootFile{{
		Src: "/usr/lib/modules/{{ .KernelVersion }}/dtb", Dst: "/boot/dtb",
	}}}
	os := NewTestOSWithPlatform(pf)
	os.PartitionTable = testdisk.MakeFakePartitionTable("/", "/boot")
	os.PartitionTable.UUID = "D209C89E-EA5E-4FBD-B161-B461CCE297E0"
	os.OSCustomizations.KernelName = "custom-kernel"
	os.OSCustomizations.KernelVersion = "7.3"
	uki := NewUKI(os.BuildPipeline(), nil)
	uki.KernelName = os.OSCustomizations.KernelName
	uki.KernelVersion = os.OSCustomizations.KernelVersion
	os.UKISource = uki

	sets, err := uki.getPackageSetChain(DISTRO_NULL)
	require.NoError(t, err)
	assert.Equal(t, []string{"custom-kernel-7.3"}, sets[0].Include)
	osSets, err := os.getPackageSetChain(DISTRO_NULL)
	require.NoError(t, err)
	for _, set := range osSets {
		assert.NotContains(t, set.Include, "custom-kernel-7.3")
	}

	err = uki.serializeStart(Inputs{Depsolved: depsolvednf.DepsolveResult{Transactions: depsolvednf.TransactionList{{{
		Name: "custom-kernel", Version: "7.3.0", Release: "65.fc46", Arch: "aarch64",
	}}}}})
	require.NoError(t, err)
	t.Cleanup(uki.serializeEnd)
	err = os.serializeStart(Inputs{})
	require.NoError(t, err, "the kernel need not be installed in the OS transaction")
	t.Cleanup(os.serializeEnd)
	assert.Equal(t, "7.3.0-65.fc46.aarch64", os.KernelVersion())

	osPipeline, err := os.serialize()
	require.NoError(t, err)
	for _, stage := range osPipeline.Stages {
		assert.NotEqual(t, "org.osbuild.kernel-modules.copy", stage.Type)
	}

	os.CopyUKIModules = true
	osPipeline, err = os.serialize()
	require.NoError(t, err)
	var moduleCopy *osbuild.Stage
	for _, stage := range osPipeline.Stages {
		if stage.Type == "org.osbuild.kernel-modules.copy" {
			moduleCopy = stage
			break
		}
	}
	require.NotNil(t, moduleCopy)
	assert.Equal(t, osbuild.NewKernelModulesCopyStage("7.3.0-65.fc46.aarch64", "uki"), moduleCopy)

	raw := NewRawImage(os.BuildPipeline(), os, DiskCustomizations{PartitioningTool: osbuild.PTSgdisk})
	pipeline, err := raw.serialize()
	require.NoError(t, err)
	var copies []osbuild.CopyStagePath
	for _, stage := range pipeline.Stages {
		if options, ok := stage.Options.(*osbuild.CopyStageOptions); ok {
			copies = append(copies, options.Paths...)
		}
	}
	assert.Contains(t, copies, osbuild.CopyStagePath{
		From: "input://root-tree/usr/lib/modules/7.3.0-65.fc46.aarch64/dtb", To: "mount://-/boot/dtb",
	})
}

func TestUKIMissingResolvedKernel(t *testing.T) {
	os := NewTestOS()
	uki := NewUKI(os.BuildPipeline(), nil)
	uki.KernelName = "custom-kernel"
	err := uki.serializeStart(Inputs{Depsolved: depsolvednf.DepsolveResult{Transactions: depsolvednf.TransactionList{{{Name: "other"}}}}})
	require.ErrorContains(t, err, `package "custom-kernel" not found`)
}

func TestUKIUkify(t *testing.T) {
	for _, tc := range []struct {
		arch string
		stub string
	}{
		{"x86_64", "linuxx64.efi.stub"},
		{"aarch64", "linuxaa64.efi.stub"},
		{"s390x", ""},
	} {
		t.Run(tc.arch, func(t *testing.T) {
			os := NewTestOS()
			tree := NewUKI(os.BuildPipeline(), nil)
			tree.KernelName = "kernel"
			tree.Strategy = UKIStrategyUkify
			tree.BaseRPMOptions.GenericEnv = map[string]string{"EXAMPLE": "preserved"}
			tree.KernelCmdline = osbuild.NewKernelCmdlineStageOptions("root-uuid", "console=ttyS0")
			image := NewUKIImage(os.BuildPipeline(), tree)
			_, err := tree.getPackageSetChain(DISTRO_NULL)
			require.NoError(t, err)
			_, err = image.serialize()
			require.ErrorContains(t, err, "source tree serialization not started")
			kernel := rpmmd.Package{
				Name: "kernel", Version: "7.3", Release: "1.fc46", Arch: tc.arch,
				Repo:     &rpmmd.RepoConfig{Id: "repo"},
				Checksum: rpmmd.Checksum{Type: "sha256", Value: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			}
			require.NoError(t, tree.serializeStart(Inputs{Depsolved: depsolvednf.DepsolveResult{
				Transactions: depsolvednf.TransactionList{{kernel}},
			}}))
			t.Cleanup(tree.serializeEnd)
			prepared, err := tree.serialize()
			require.NoError(t, err)
			require.Len(t, prepared.Stages, 4)
			options := prepared.Stages[0].Options.(*osbuild.RPMStageOptions)
			assert.True(t, options.DisableDracut)
			assert.Nil(t, options.KernelInstallEnv)
			assert.Equal(t, map[string]string{"EXAMPLE": "preserved", "KERNEL_INSTALL_PLUGINS": "/usr/bin/true"}, options.GenericEnv)
			assert.Equal(t, map[string]string{"EXAMPLE": "preserved"}, tree.BaseRPMOptions.GenericEnv)
			assert.Equal(t, osbuild.NewKernelCmdlineStage(tree.KernelCmdline), prepared.Stages[1])
			dracut := prepared.Stages[3].Options.(*osbuild.DracutStageOptions)
			assert.Equal(t, []string{kernel.EVRA()}, dracut.Kernel)
			assert.Equal(t, []string{"--no-uefi", "/boot/initramfs.img"}, dracut.Extra)
			assert.True(t, dracut.EarlyMicrocode)
			assert.Empty(t, tree.getInline())
			assembled, err := image.serialize()
			if tc.stub == "" {
				require.ErrorContains(t, err, "unsupported kernel architecture")
				return
			}
			require.NoError(t, err)
			require.Len(t, assembled.Stages, 2)
			stage := assembled.Stages[1]
			assert.Equal(t, "org.osbuild.ukify", stage.Type)
			assert.Equal(t, osbuild.UkifyStageInputs{"tree": osbuild.NewTreeInput("name:uki")}, stage.Inputs)
			ukify := stage.Options.(*osbuild.UkifyStageOptions)
			assert.Equal(t, ukiOutputDir+"/uki.efi", ukify.Filename)
			assert.Equal(t, "input://tree/usr/lib/modules/"+kernel.EVRA()+"/vmlinuz", ukify.Linux)
			assert.Equal(t, "input://tree/usr/lib/systemd/boot/efi/"+tc.stub, ukify.Stub)
			assert.Equal(t, []string{"input://tree/boot/initramfs.img"}, ukify.Initrd)
			assert.Equal(t, "input://tree/usr/lib/os-release", ukify.OSRelease)
			assert.Equal(t, kernel.EVRA(), ukify.Uname)
			require.NotNil(t, ukify.Cmdline)
			assert.Equal(t, "@/run/osbuild/inputs/tree/etc/kernel/cmdline", *ukify.Cmdline)
		})
	}
}

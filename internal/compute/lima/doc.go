// Package lima runs the local instance as a Lima virtual machine.
//
// On macOS the VM uses Apple's Virtualization framework (vmType: vz). On
// Linux it uses QEMU (vmType: qemu). On other platforms every operation
// returns [ErrUnsupportedPlatform]. There is one VM, named [limaInstanceName],
// and every operation blocks until it completes.
//
//	err := lima.CreateInstance(ctx, imagePath, enrollment)
//	state, err := lima.ReadInstanceState(ctx)
//	code, err := lima.ExecInstance(ctx, os.Stdout, os.Stderr, "uname", "-a")
//	err = lima.StopInstance(ctx)
//	err = lima.StartInstance(ctx)
//	err = lima.RemoveInstance(ctx)
//
// imagePath is a qcow2 disk image on this computer. The compute package pulls
// it from the Crucible registry before creating the instance.
//
// Lima is downloaded on first use, about 30 MB, and reaches the VM over SSH
// with ControlMaster, which on macOS requires the user to be in the "staff"
// group.
package lima

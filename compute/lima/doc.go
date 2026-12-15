// Package lima runs the local instance as a Lima virtual machine.
//
// On macOS the VM uses Apple's Virtualization framework (vmType: vz). On
// Linux it uses QEMU (vmType: qemu). On other platforms every operation
// returns [ErrUnsupportedPlatform]. There is one VM, named [limaInstanceName],
// and every operation blocks until it completes. [New] takes the directory
// Lima is installed in and the Lima home that keeps the VM.
//
//	vm, err := lima.New(limaDir, limaHome)
//	err = vm.CreateInstance(ctx, imagePath, userData, ports)
//	state, err := vm.ReadInstanceState(ctx)
//	code, err := vm.ExecInstance(ctx, os.Stdout, os.Stderr, "uname", "-a")
//	err = vm.StopInstance(ctx)
//	err = vm.StartInstance(ctx)
//	err = vm.RemoveInstance(ctx)
//
// imagePath is a qcow2 disk image on this computer. userData is written into
// the VM at [UserDataPath] on every boot, and each port in ports is forwarded
// to the same port at [Address] on this computer. Nothing on this computer is
// shared into the VM.
//
// Lima is downloaded on first use, about 30 MB, and reaches the VM over SSH
// with ControlMaster, which on macOS requires the user to be in the "staff"
// group.
package lima

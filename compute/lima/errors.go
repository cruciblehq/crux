package lima

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrUnsupportedPlatform        = crex.New("unsupported platform")
	ErrInstanceNotCreated         = crex.New("instance has not been created")
	ErrInstanceAlreadyProvisioned = crex.New("instance is already provisioned")
	ErrInstanceNotRunning         = crex.New("instance is not running")
	ErrInstanceCreate             = crex.New("failed to create instance")
	ErrInstanceStart              = crex.New("failed to start instance")
	ErrInstanceStop               = crex.New("failed to stop instance")
	ErrInstanceDestroy            = crex.New("failed to destroy instance")
	ErrImageUpload                = crex.New("failed to upload image")
	ErrInstanceExec               = crex.New("failed to execute command in instance")
	ErrInstanceConfig             = crex.New("failed to generate instance configuration")
	ErrLimaDownload               = crex.New("failed to download lima")
	ErrLimaCtl                    = crex.New("limactl command failed")
)

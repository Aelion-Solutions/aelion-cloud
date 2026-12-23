package ctl

import (
	"fmt"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
)

// Unregister stops the daemon if needed and removes local registration credentials.
func Unregister(dataDir string) (bool, error) {
	if !auth.CredentialsExist(dataDir) {
		return false, nil
	}
	if st, _ := GetDaemonStatus(); st.Running {
		fmt.Println("Stopping daemon before unregister...")
		if _, err := StopDaemon(false); err != nil {
			return false, err
		}
		if st, _ := GetDaemonStatus(); st.Running {
			fmt.Println("Force-stopping daemon...")
			if _, err := StopDaemon(true); err != nil {
				return false, err
			}
		}
		WaitForLogRelease()
	}
	return auth.Unregister(dataDir)
}

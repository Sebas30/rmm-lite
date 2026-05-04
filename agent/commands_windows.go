//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// executeCommand recibe el nombre del comando y lo ejecuta en Windows
func executeCommand(cmd string) error {
	switch cmd {
	case "reboot":
		return runShutdown("/r", "/t", "0", "/f")
	case "shutdown":
		return runShutdown("/s", "/t", "0", "/f")
	case "logout":
		return runShutdown("/l")
	case "suspend":
		return setSuspendState(false) // false = sleep
	case "hibernate":
		return setSuspendState(true) // true = hibernate
	default:
		return fmt.Errorf("comando desconocido: %s", cmd)
	}
}

// runShutdown ejecuta el comando shutdown.exe de Windows
func runShutdown(args ...string) error {
	cmd := exec.Command("shutdown.exe", args...)
	// Ocultar ventana de consola
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

// setSuspendState llama a la API de Windows para suspender o hibernar
// hibernate=true → hibernar; hibernate=false → suspender
func setSuspendState(hibernate bool) error {
	// Necesitamos privilegios para ajustar el estado de energía
	if err := enableShutdownPrivilege(); err != nil {
		return fmt.Errorf("no se pudo obtener privilegio: %w", err)
	}

	powrprof := windows.NewLazySystemDLL("powrprof.dll")
	setSuspend := powrprof.NewProc("SetSuspendState")

	hibernateFlag := uintptr(0)
	if hibernate {
		hibernateFlag = 1
	}
	// SetSuspendState(Hibernate, ForceCritical, DisableWakeEvent)
	ret, _, err := setSuspend.Call(hibernateFlag, 0, 0)
	if ret == 0 {
		return fmt.Errorf("SetSuspendState falló: %v", err)
	}
	return nil
}

// enableShutdownPrivilege le da al proceso permiso para apagar/suspender el sistema
func enableShutdownPrivilege() error {
	var token windows.Token
	currentProcess := windows.CurrentProcess()
	err := windows.OpenProcessToken(currentProcess,
		windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token)
	if err != nil {
		return err
	}
	defer token.Close()

	var luid windows.LUID
	privilegeName, _ := windows.UTF16PtrFromString("SeShutdownPrivilege")
	if err := windows.LookupPrivilegeValue(nil, privilegeName, &luid); err != nil {
		return err
	}

	tp := windows.Tokenprivileges{
		PrivilegeCount: 1,
		Privileges: [1]windows.LUIDAndAttributes{
			{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED},
		},
	}
	return windows.AdjustTokenPrivileges(token, false, &tp, 0, nil, nil)
}

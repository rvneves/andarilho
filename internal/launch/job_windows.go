package launch

import (
	"errors"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var ntResumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

// iniciarNoJob inicia cmd dentro de um Job Object com
// JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE: fechar o job (fechar()) mata o filho e
// todos os descendentes que ainda estiverem rodando (MCPs, shells, servidores
// que o Claude Code deixou para trás), antes de o Andarilho guardar o perfil
// no cofre.
//
// O processo nasce suspenso (CREATE_SUSPENDED), entra no job e só então é
// retomado (NtResumeProcess: o os/exec não expõe o handle da thread
// principal), então não há janela em que ele possa abrir um processo fora
// do job. Se o Windows recusar o job (por exemplo, o Andarilho já roda num
// job que proíbe aninhar), o filho roda assim mesmo, sem a garantia.
func iniciarNoJob(cmd *exec.Cmd) (fechar func(), err error) {
	job, err := novoJob()
	if err != nil {
		return func() {}, cmd.Start()
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	if err := cmd.Start(); err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	fechar = func() { windows.CloseHandle(job) }
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, uint32(cmd.Process.Pid))
	if err != nil {
		// sem handle não dá nem para retomar: o filho ficaria parado.
		cmd.Process.Kill()
		cmd.Wait()
		fechar()
		return nil, err
	}
	defer windows.CloseHandle(h)
	if windows.AssignProcessToJobObject(job, h) != nil {
		fechar() // segue sem job
		fechar = func() {}
	}
	if r, _, _ := ntResumeProcess.Call(uintptr(h)); r != 0 {
		cmd.Process.Kill()
		cmd.Wait()
		fechar()
		return nil, errors.New("launch: não consegui retomar o processo do Claude Code")
	}
	return fechar, nil
}

func novoJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// IniciarNoJob expõe iniciarNoJob para outros pacotes (ex.: internal/tor
// sobe o tor.exe no mesmo Job Object, para morrer junto na saída).
func IniciarNoJob(cmd *exec.Cmd) (fechar func(), err error) { return iniciarNoJob(cmd) }

//go:build !((darwin || (linux && !baremetal && !nintendoswitch)) && (386 || amd64 || arm64) && !scheduler.asyncify)

package runtime

func Callers(skip int, pc []uintptr) int {
	return 0
}

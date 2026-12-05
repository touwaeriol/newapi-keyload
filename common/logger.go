package common

import (
	"fmt"
	"log"
	"os"
)

var (
	infoLogger  = log.New(os.Stdout, "[SYS] ", log.LstdFlags)
	errorLogger = log.New(os.Stderr, "[ERR] ", log.LstdFlags)
)

func SysLog(msg string) {
	infoLogger.Println(msg)
}

func SysLogf(format string, args ...any) {
	infoLogger.Println(fmt.Sprintf(format, args...))
}

func SysError(msg string) {
	errorLogger.Println(msg)
}

func SysErrorf(format string, args ...any) {
	errorLogger.Println(fmt.Sprintf(format, args...))
}

func FatalLog(msg string) {
	errorLogger.Println("[FATAL] " + msg)
	os.Exit(1)
}
